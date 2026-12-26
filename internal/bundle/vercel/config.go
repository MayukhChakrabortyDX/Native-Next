package vercel

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// NextConfigRules captures static `redirects`, `rewrites`, `headers`, `basePath`,
// `trailingSlash`, `images`, and dynamic `turbopack.resolveAlias` from `next.config.*`.
type NextConfigRules struct {
	BasePath       string
	TrailingSlash  bool
	Images         bool
	Redirects      []RouteRule
	Rewrites       []RouteRule
	Headers        []RouteRule
	ResolveAliases map[string]string
}

// LoadNextConfig inspects `next.config.{ts,mjs,js}` in projectDir using the
// official Microsoft TypeScript/tsc AST (zero regexes) and evaluates plugin-produced
// `turbopack.resolveAlias` entries via Node.js when available.
func LoadNextConfig(projectDir string) *NextConfigRules {
	rules := &NextConfigRules{}
	var raw []byte
	var name string
	var fullPath string
	for _, cand := range []string{"next.config.ts", "next.config.mjs", "next.config.js"} {
		p := filepath.Join(projectDir, cand)
		b, err := os.ReadFile(p)
		if err == nil {
			raw = b
			name = cand
			fullPath = p
			break
		}
	}
	if len(raw) == 0 {
		return rules
	}
	astCfg := tsshim.ExtractNextConfig(name, string(raw))
	rules.BasePath = astCfg.BasePath
	rules.TrailingSlash = astCfg.TrailingSlash
	rules.Images = astCfg.Images

	for _, r := range astCfg.Redirects {
		status := 307
		if r.Permanent {
			status = 308
		}
		rules.Redirects = append(rules.Redirects, RouteRule{
			Src:     r.Source,
			Status:  status,
			Headers: map[string]string{"Location": r.Destination},
		})
	}
	for _, r := range astCfg.Rewrites {
		rules.Rewrites = append(rules.Rewrites, RouteRule{
			Src:  r.Source,
			Dest: r.Destination,
		})
	}
	for _, h := range astCfg.Headers {
		rules.Headers = append(rules.Headers, RouteRule{
			Src:      h.Source,
			Headers:  h.Headers,
			Continue: true,
		})
	}
	if aliases := evalNextConfigResolveAliases(projectDir, fullPath); len(aliases) > 0 {
		rules.ResolveAliases = aliases
	}
	return rules
}

// evalNextConfigResolveAliases evaluates `next.config.{ts,mjs,js}` in Node.js (the same way
// Next.js 16 evaluates plugin wrappers like `createNextIntlPlugin` or `withMDX`) and extracts
// `turbopack.resolveAlias` / `experimental.turbo.resolveAlias` with paths resolved to projectDir.
func evalNextConfigResolveAliases(projectDir, cfgPath string) map[string]string {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		return nil
	}
	tmpDir, err := os.MkdirTemp("", "nat-nextcfg-*")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(tmpDir)

	outFile := filepath.Join(tmpDir, "next.config.cjs")
	res := api.Build(api.BuildOptions{
		EntryPoints: []string{cfgPath},
		Outfile:     outFile,
		Bundle:      true,
		Packages:    api.PackagesExternal,
		Format:      api.FormatCommonJS,
		Platform:    api.PlatformNode,
		Target:      api.ES2022,
		Write:       true,
	})
	if len(res.Errors) > 0 {
		return nil
	}
	script := `
const mod = require(process.argv[1]);
(async () => {
  let cfg = mod && mod.default ? mod.default : mod;
  if (typeof cfg === "function") cfg = await cfg("phase-production-build", { defaultConfig: {} });
  const aliases = (cfg && cfg.turbopack && cfg.turbopack.resolveAlias)
    || (cfg && cfg.experimental && cfg.experimental.turbo && cfg.experimental.turbo.resolveAlias)
    || {};
  process.stdout.write(JSON.stringify(aliases));
})().catch(() => process.stdout.write("{}"));
`
	cmd := exec.Command(nodeBin, "-e", script, outFile)
	cmd.Dir = projectDir
	cmd.Env = append(os.Environ(), "NODE_ENV=production", "NODE_PATH="+filepath.Join(projectDir, "node_modules"))
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return nil
	}
	var rawAliases map[string]any
	if err := json.Unmarshal(out, &rawAliases); err != nil || len(rawAliases) == 0 {
		return nil
	}
	resolved := map[string]string{}
	for k, v := range rawAliases {
		s, ok := v.(string)
		if !ok || s == "" {
			continue
		}
		if strings.HasPrefix(s, ".") {
			abs := filepath.Clean(filepath.Join(projectDir, filepath.FromSlash(s)))
			if _, statErr := os.Stat(abs); statErr == nil {
				resolved[k] = abs
				continue
			}
		}
		resolved[k] = s
	}
	return resolved
}
