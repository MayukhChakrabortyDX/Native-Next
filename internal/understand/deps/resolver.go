package deps

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Tier classifies how `ncc` handles a dependency declared in package.json.
type Tier string

const (
	TierBuiltin     Tier = "builtin"      // next, react, react-dom (compiled or shimmed natively)
	TierReactCompat Tier = "react-compat" // third-party pkg referencing react/react-dom (aliased to @native-next/react-compat)
	TierPure        Tier = "pure"         // pure JS/TS pkg with zero React dependency (bundled as-is)
)

// Dep describes a classified dependency from the target project's package.json.
type Dep struct {
	Name    string
	Version string
	Tier    Tier
}

// Report summarizes all dependencies inspected in the target project.
type Report struct {
	Deps        []Dep
	PureCount   int
	CompatCount int
}

type pkgJSON struct {
	Dependencies     map[string]string `json:"dependencies"`
	PeerDependencies map[string]string `json:"peerDependencies"`
}

// Analyze inspects projectDir/package.json and classifies every dependency into
// builtin, react-compat (aliased via esbuild), or pure JS (zero overhead).
func Analyze(projectDir string) *Report {
	rep := &Report{}
	raw, err := os.ReadFile(filepath.Join(projectDir, "package.json"))
	if err != nil {
		return rep
	}
	var rootPkg pkgJSON
	if err := json.Unmarshal(raw, &rootPkg); err != nil {
		return rep
	}

	names := make([]string, 0, len(rootPkg.Dependencies))
	for name := range rootPkg.Dependencies {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		ver := rootPkg.Dependencies[name]
		tier := classify(projectDir, name)
		switch tier {
		case TierPure:
			rep.PureCount++
		case TierReactCompat:
			rep.CompatCount++
		}
		rep.Deps = append(rep.Deps, Dep{
			Name:    name,
			Version: ver,
			Tier:    tier,
		})
	}
	return rep
}

func classify(projectDir, name string) Tier {
	switch name {
	case "next", "react", "react-dom":
		return TierBuiltin
	}
	depPkgPath := filepath.Join(projectDir, "node_modules", filepath.FromSlash(name), "package.json")
	raw, err := os.ReadFile(depPkgPath)
	if err != nil {
		return TierPure
	}
	var depPkg pkgJSON
	if err := json.Unmarshal(raw, &depPkg); err != nil {
		return TierPure
	}
	for k := range depPkg.Dependencies {
		if k == "react" || k == "react-dom" || strings.HasPrefix(k, "react/") {
			return TierReactCompat
		}
	}
	for k := range depPkg.PeerDependencies {
		if k == "react" || k == "react-dom" || strings.HasPrefix(k, "react/") {
			return TierReactCompat
		}
	}
	return TierPure
}
