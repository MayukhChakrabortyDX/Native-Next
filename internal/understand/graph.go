package understand

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
	"github.com/tidwall/jsonc"
)

// buildBoundaryGraph computes the RSC Server vs. Client boundary sets on ProjectGraph
// using official TypeScript/tsc AST imports and tsconfig path aliases.
func buildBoundaryGraph(g *ProjectGraph) {
	g.ClientBoundaries = map[string]bool{}
	g.ServerClientEntries = map[string]bool{}
	g.ServerClientExports = map[string][]string{}
	g.ClientExports = map[string]ClientExportInfo{}
	g.ServerOnlyModules = map[string]bool{}
	g.ServerRoutes = map[string]bool{}
	g.ServerGraph = map[string]bool{}
	g.ClientGraph = map[string]bool{}

	aliases := loadUnderstandTSAliases(g.ProjectDir)

	// 1. Collect all `"use client"` boundaries and direct server-only modules.
	type edgeImport struct {
		target  string
		exports []string // "*" for namespace/side-effect, "default" for default, or named export
	}
	adj := make(map[string][]string, len(g.Modules))
	adjImports := make(map[string][]edgeImport, len(g.Modules))
	for p, mod := range g.Modules {
		norm := filepath.Clean(p)
		if mod.Directive == "use client" {
			g.ClientBoundaries[norm] = true
			if mod.AST != nil {
				hasDef, named := tsshim.ExportedNames(mod.AST)
				g.ClientExports[norm] = ClientExportInfo{HasDefault: hasDef, Named: named}
			}
		}
		if isServerFilename(norm) {
			g.ServerOnlyModules[norm] = true
		}
		if mod.AST == nil {
			continue
		}
		for _, imp := range tsshim.ExtractImports(mod.AST) {
			if imp.IsTypeOnly {
				continue
			}
			spec := imp.Specifier
			if isServerOnlySpecifier(spec) {
				g.ServerOnlyModules[norm] = true
				continue
			}
			if target, ok := resolveLocalImport(norm, spec, aliases, g.Modules); ok {
				adj[norm] = append(adj[norm], target)
				var syms []string
				if imp.NamespaceName != "" || imp.IsSideOnly {
					syms = append(syms, "*")
				} else {
					if imp.DefaultName != "" {
						syms = append(syms, "default")
					}
					for _, n := range imp.Named {
						if !n.IsTypeOnly && n.Imported != "" {
							syms = append(syms, n.Imported)
						}
					}
				}
				if len(syms) > 0 {
					adjImports[norm] = append(adjImports[norm], edgeImport{target: target, exports: syms})
				}
			}
		}
	}

	// 2. Fixed-point propagation of ServerOnlyModules through non-client modules.
	changed := true
	for changed {
		changed = false
		for p, deps := range adj {
			if g.ClientBoundaries[p] || g.ServerOnlyModules[p] {
				continue
			}
			for _, dep := range deps {
				if g.ClientBoundaries[dep] {
					continue
				}
				if g.ServerOnlyModules[dep] {
					g.ServerOnlyModules[p] = true
					changed = true
					break
				}
			}
		}
	}

	// 3. Classify dynamic RSC Server Routes:
	// A route is an RSC Server Route when its Page or any enclosing Layout is NOT `"use client"`
	// AND either reaches a ServerOnlyModule OR exports an `async` default component.
	isAsyncServerComponent := func(p string) bool {
		mod := g.Modules[p]
		if mod == nil || mod.Directive == "use client" || mod.AST == nil {
			return false
		}
		if g.ServerOnlyModules[filepath.Clean(p)] {
			return true
		}
		for _, fn := range tsshim.TopLevelFunctions(mod.AST) {
			if fn.IsDefault && fn.IsAsync {
				return true
			}
		}
		return false
	}

	var serverRoots []string
	for _, r := range g.Manifest.Routes {
		isServer := isAsyncServerComponent(r.PageFile)
		if !isServer {
			for _, lf := range r.Layouts {
				if isAsyncServerComponent(lf) {
					isServer = true
					break
				}
			}
		}
		if isServer {
			g.ServerRoutes[r.URLPath] = true
			serverRoots = append(serverRoots, filepath.Clean(r.PageFile))
			for _, lf := range r.Layouts {
				serverRoots = append(serverRoots, filepath.Clean(lf))
			}
			for _, sf := range r.ParallelSlots {
				serverRoots = append(serverRoots, filepath.Clean(sf))
			}
		}
	}

	// 4. Compute ServerGraph (reachable from serverRoots stopping at `"use client"`),
	// and record the exact set of `"use client"` modules & exported symbols reachable from
	// Server Components (`ServerClientEntries` / `ServerClientExports`) so only actual RSC
	// islands and their used exports become dynamic split entrypoints.
	serverClientSymSet := map[string]map[string]bool{}
	recordClientSym := func(target string, syms []string) {
		g.ServerClientEntries[target] = true
		if serverClientSymSet[target] == nil {
			serverClientSymSet[target] = map[string]bool{}
		}
		for _, s := range syms {
			serverClientSymSet[target][s] = true
		}
	}
	var walkServer func(p string)
	walkServer = func(p string) {
		if g.ClientBoundaries[p] {
			recordClientSym(p, []string{"default"})
			return
		}
		if g.ServerGraph[p] {
			return
		}
		g.ServerGraph[p] = true
		for _, ei := range adjImports[p] {
			if g.ClientBoundaries[ei.target] {
				recordClientSym(ei.target, ei.exports)
			} else {
				walkServer(ei.target)
			}
		}
	}
	for _, root := range serverRoots {
		walkServer(root)
	}
	for target, set := range serverClientSymSet {
		var list []string
		for s := range set {
			list = append(list, s)
		}
		g.ServerClientExports[target] = list
	}

	// 5. Compute ClientGraph (reachable from all `"use client"` boundaries).
	var walkClient func(p string)
	walkClient = func(p string) {
		if g.ClientGraph[p] {
			return
		}
		g.ClientGraph[p] = true
		for _, dep := range adj[p] {
			walkClient(dep)
		}
	}
	for cb := range g.ClientBoundaries {
		walkClient(cb)
	}
}

func isServerOnlySpecifier(spec string) bool {
	switch spec {
	case "server-only", "next/headers", "next/server":
		return true
	}
	return strings.HasPrefix(spec, "node:")
}

func isServerFilename(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return strings.Contains(base, ".server.")
}

func resolveLocalImport(fromFile, spec string, aliases map[string]string, mods map[string]*ParsedModule) (string, bool) {
	var base string
	if strings.HasPrefix(spec, ".") {
		base = filepath.Join(filepath.Dir(fromFile), filepath.FromSlash(spec))
	} else {
		for prefix, target := range aliases {
			if strings.HasPrefix(spec, prefix) {
				rest := strings.TrimPrefix(spec, prefix)
				base = filepath.Join(target, filepath.FromSlash(rest))
				break
			}
		}
	}
	if base == "" {
		return "", false
	}
	base = filepath.Clean(base)
	candidates := []string{
		base,
		base + ".tsx", base + ".ts", base + ".jsx", base + ".js",
		filepath.Join(base, "index.tsx"), filepath.Join(base, "index.ts"),
		filepath.Join(base, "index.jsx"), filepath.Join(base, "index.js"),
	}
	for _, c := range candidates {
		if _, ok := mods[c]; ok {
			return c, true
		}
	}
	return "", false
}

func loadUnderstandTSAliases(projectDir string) map[string]string {
	out := map[string]string{}
	raw, err := os.ReadFile(filepath.Join(projectDir, "tsconfig.json"))
	if err != nil {
		return out
	}
	var cfg struct {
		CompilerOptions struct {
			BaseURL string              `json:"baseUrl"`
			Paths   map[string][]string `json:"paths"`
		} `json:"compilerOptions"`
	}
	if json.Unmarshal(jsonc.ToJSON(raw), &cfg) != nil {
		return out
	}
	base := projectDir
	if cfg.CompilerOptions.BaseURL != "" {
		base = filepath.Join(projectDir, cfg.CompilerOptions.BaseURL)
	}
	for k, targets := range cfg.CompilerOptions.Paths {
		if len(targets) == 0 {
			continue
		}
		prefix := strings.TrimSuffix(k, "*")
		t := strings.TrimSuffix(targets[0], "*")
		out[prefix] = filepath.Clean(filepath.Join(base, filepath.FromSlash(t)))
	}
	return out
}
