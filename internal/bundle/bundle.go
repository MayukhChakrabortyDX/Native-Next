package bundle

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/evanw/esbuild/pkg/api"
	"github.com/mayukh/native-next/internal/construct"
	nccerr "github.com/mayukh/native-next/internal/errors"
	"github.com/mayukh/native-next/internal/link"
	"github.com/mayukh/native-next/internal/transform"
	"github.com/mayukh/native-next/internal/understand"
	"github.com/mayukh/native-next/internal/bundle/vercel"
	"github.com/tidwall/jsonc"
)

// Output holds byte totals produced by Layer 4 (Bundling).
type Output struct {
	JSBytes  int64
	CSSBytes int64
}

type tsConfigJSON struct {
	CompilerOptions struct {
		BaseURL string              `json:"baseUrl"`
		Paths   map[string][]string `json:"paths"`
	} `json:"compilerOptions"`
}


// Emit runs the built-in esbuild bundler over Layer 3's ConstructedApp to produce
// code-split, minified Vercel Build Output API v3 artifacts (`.vercel/output/`).
func Emit(g *understand.ProjectGraph, tr *transform.Result, app *construct.App) (out *Output, err error) {
	return EmitWithProgress(g, tr, app, nil)
}

// EmitWithProgress runs Emit while streaming non-blocking per-target progress
// updates into the 5-spinner console reporter.
func EmitWithProgress(g *understand.ProjectGraph, tr *transform.Result, app *construct.App, onProgress func(stage, label string, done bool)) (out *Output, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = nccerr.FromPanic(r)
		}
	}()
	report := func(label string, done bool) {
		if onProgress != nil {
			onProgress("bundle", label, done)
		}
	}

	out = &Output{}

	tsAliases := loadTSConfigAliases(g.ProjectDir, g.ScanRoot, app.StageRoot)
	aliases := map[string]string{
		"@native-next/runtime":      app.RuntimePath,
		"@native-next/next":         app.ShimsPath,
		"@native-next/server":       app.NextServerPath,
		"@native-next/react-compat": app.ReactCompat,
		"react":                     app.ReactCompat,
		"react-dom":                 app.ReactCompat,
		"react-dom/client":          app.ReactCompat,
		"react-dom/server":          app.ReactCompat,
		"react-dom/static":          app.ReactCompat,
		"react/jsx-runtime":         app.JSXRuntimePath,
		"react/jsx-dev-runtime":     app.JSXRuntimePath,
		"react/compiler-runtime":    app.ReactCompat,
	}
	for k, v := range tsAliases {
		aliases[k] = v
	}

	// Build Next.js-standard client Define map from .env* + os.Environ (NODE_ENV + NEXT_PUBLIC_* only).
	clientDefine := loadClientDefine(g.ProjectDir)

	// 1. Client bundle (code-split, tree-shaken, minified; esbuild owns font/image asset hashing & emission)
	report("client entry + assets", false)
	buildRes := api.Build(api.BuildOptions{
		EntryPoints:       []string{app.EntryPath},
		Outdir:            app.NNDir,
		PublicPath:        "/_nn/",
		AssetNames:        "assets/[name]-[hash]",
		Bundle:            true,
		Splitting:         true,
		Format:            api.FormatESModule,
		Platform:          api.PlatformBrowser,
		Target:            api.ES2020,
		MinifyWhitespace:  true,
		MinifyIdentifiers: true,
		MinifySyntax:      true,
		EntryNames:        "[name]-[hash]",
		ChunkNames:        "chunk-[hash]",
		Loader:            assetLoaders(),
		Write:             true,
		Metafile:          true,
		Define:            clientDefine,
		NodePaths:         []string{filepath.Join(g.ProjectDir, "node_modules")},
		Alias:             aliases,
		Plugins: []api.Plugin{
			markerModulesPlugin(),
			clientNextShimsPlugin(),
			nextFontsPlugin(g.ProjectDir, g.LocalFonts),
			cssNodeModulesAssetPlugin(g.ProjectDir),
			stagedRelativeFilesPlugin(g.ProjectDir, g.ScanRoot, app.StageRoot),
			staticImagePlugin(g.ScanRoot, app.StageRoot),
			tsPathAliasPlugin(tsAliases),
		},
	})
	report("client entry + assets", true)
	if len(buildRes.Errors) > 0 {
		return out, fmt.Errorf("bundler error%s", formatBundleErrors(buildRes.Errors))
	}

	// Whole-program compilation-unit chunk linker (LTO): coalesce micro-chunks using
	// esbuild's Metafile graph while preserving 100% singleton & dynamic-split semantics.
	var modulePreloads []string
	if os.Getenv("NAT_NO_LINK") != "1" && os.Getenv("NCC_NO_LINK") != "1" {
		report("link compilation units", false)
		linkStats, linkErr := link.LinkChunks(app.NNDir, buildRes.Metafile, link.Options{})
		report("link compilation units", true)
		if linkErr != nil {
			return out, nccerr.Wrap(nccerr.CodeBundle, "link", "chunk linker", linkErr)
		}
		if linkStats != nil {
			modulePreloads = linkStats.EntryPreloads
			if os.Getenv("NAT_VERBOSE") == "1" || os.Getenv("NCC_VERBOSE") == "1" {
				fmt.Printf("[nat link] chunks: %d -> %d (sole=%d, exact=%d, cost=%d, dyn=%d) | js: %.1f KB -> %.1f KB\n",
					linkStats.BeforeChunks, linkStats.AfterChunks,
					linkStats.MergedSole, linkStats.MergedExact, linkStats.MergedCost, linkStats.MergedDyn,
					float64(linkStats.BeforeBytes)/1024, float64(linkStats.AfterBytes)/1024)
			}
		}
	}

	fontPreloads := extractFontPreloads(buildRes.Metafile, app.NNDir, g.LocalFonts)
	fontPreloadsJSON, _ := json.Marshal(fontPreloads)
	if len(fontPreloads) == 0 {
		fontPreloadsJSON = []byte("[]")
	}
	modulePreloadsJSON, _ := json.Marshal(modulePreloads)
	if len(modulePreloads) == 0 {
		modulePreloadsJSON = []byte("[]")
	}

	// Locate hashed entry JS & CSS
	var entryJS, entryCSS string
	entries, err := os.ReadDir(app.NNDir)
	if err != nil {
		return out, nccerr.Wrap(nccerr.CodeBundle, "bundle", "read static/_nn", err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, infoErr := e.Info()
		if infoErr != nil {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".js") {
			out.JSBytes += info.Size()
			if strings.HasPrefix(name, "entry-") {
				entryJS = "/_nn/" + name
			}
		} else if strings.HasSuffix(name, ".css") {
			out.CSSBytes += info.Size()
			if strings.HasPrefix(name, "entry-") || entryCSS == "" {
				entryCSS = "/_nn/" + name
			}
		}
	}
	if entryJS == "" {
		return out, nccerr.Wrap(nccerr.CodeBundle, "bundle", "locate entry-*.js", fmt.Errorf("entry script missing"))
	}

	serverAliases := map[string]string{
		"@native-next/server":       app.NextServerPath,
		"@native-next/next":         app.ShimsPath,
		"@native-next/runtime":      app.RuntimePath,
		"@native-next/react-compat": app.ReactCompat,
		"react":                     app.ReactCompat,
		"react-dom":                 app.ReactCompat,
		"react-dom/client":          app.ReactCompat,
		"react-dom/server":          app.ReactCompat,
		"react-dom/static":          app.ReactCompat,
		"react/jsx-runtime":         app.JSXRuntimePath,
		"react/jsx-dev-runtime":     app.JSXRuntimePath,
		"react/compiler-runtime":    app.ReactCompat,
		"next/server":               app.NextServerPath,
		"next/headers":              app.NextServerPath,
		"next/cache":                app.NextServerPath,
		"next/navigation":           app.NextServerPath,
	}
	for k, v := range tsAliases {
		serverAliases[k] = v
	}
	serverPlugins := []api.Plugin{markerModulesPlugin(), useCachePlugin(), tsPathAliasPlugin(tsAliases)}
	nodePaths := []string{filepath.Join(g.ProjectDir, "node_modules")}

	// 2. Middleware / Proxy Edge function
	if g.Manifest.MiddlewareFile != "" {
		report("middleware (_middleware.func)", false)
		mwDir := filepath.Join(app.OutDir, "functions", "_middleware.func")
		if err := os.MkdirAll(mwDir, 0o755); err != nil {
			report("middleware (_middleware.func)", true)
			return out, nccerr.Wrap(nccerr.CodeBundle, "bundle", "mkdir _middleware.func", err)
		}
		if err := os.WriteFile(filepath.Join(mwDir, ".vc-config.json"), []byte(`{"runtime":"edge","entrypoint":"index.mjs"}`), 0o644); err != nil {
			report("middleware (_middleware.func)", true)
			return out, nccerr.Wrap(nccerr.CodeBundle, "bundle", "write middleware .vc-config.json", err)
		}
		mwRes := api.Build(api.BuildOptions{
			EntryPoints: []string{g.Manifest.MiddlewareFile},
			Outfile:     filepath.Join(mwDir, "index.mjs"),
			Bundle:      true,
			Format:      api.FormatESModule,
			Platform:    api.PlatformNode,
			Target:      api.ES2022,
			NodePaths:   nodePaths,
			Alias:       serverAliases,
			Plugins:     serverPlugins,
			Write:       true,
		})
		report("middleware (_middleware.func)", true)
		if len(mwRes.Errors) > 0 {
			return out, fmt.Errorf("middleware bundle error: %s", mwRes.Errors[0].Text)
		}
	}

	// 3. API Route handlers (`route.ts`) — bounded 5-worker pool for live 5-spinner feedback + parallel throughput
	if nAPI := len(g.Manifest.APIRoutes); nAPI > 0 {
		apiErrs := make([]error, nAPI)
		jobs := make(chan int, nAPI)
		for i := range g.Manifest.APIRoutes {
			jobs <- i
		}
		close(jobs)
		workers := 5
		if nAPI < workers {
			workers = nAPI
		}
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range jobs {
					apiRoute := g.Manifest.APIRoutes[idx]
					lbl := "api " + apiRoute.URLPath
					report(lbl, false)
					funcDir, ferr := vercel.WriteAPIFuncConfig(app.OutDir, apiRoute.URLPath)
					if ferr != nil {
						apiErrs[idx] = nccerr.Wrap(nccerr.CodeBundle, "bundle", apiRoute.URLPath, ferr)
						report(lbl, true)
						continue
					}
					apiRes := api.Build(api.BuildOptions{
						EntryPoints: []string{apiRoute.File},
						Outfile:     filepath.Join(funcDir, "index.mjs"),
						Bundle:      true,
						Format:      api.FormatESModule,
						Platform:    api.PlatformNode,
						Target:      api.ES2022,
						NodePaths:   nodePaths,
						Alias:       serverAliases,
						Plugins:     serverPlugins,
						Write:       true,
					})
					report(lbl, true)
					if len(apiRes.Errors) > 0 {
						apiErrs[idx] = fmt.Errorf("API route %s bundle error: %s", apiRoute.URLPath, apiRes.Errors[0].Text)
					}
				}
			}()
		}
		wg.Wait()
		for _, aerr := range apiErrs {
			if aerr != nil {
				return out, aerr
			}
		}
	}

	// 4. `'use server'` Action functions
	var actionIDs []string
	for _, act := range tr.Actions {
		lbl := "action " + act.Name
		report(lbl, false)
		funcDir, err := vercel.WriteActionFuncConfig(app.OutDir, act.ID)
		if err != nil {
			report(lbl, true)
			return out, nccerr.Wrap(nccerr.CodeBundle, "bundle", act.ID, err)
		}
		wrapperSrc := fmt.Sprintf(
			"import { %s } from %q;\nexport default async function handler(req, res) {\n  if (req.method !== 'POST') { res.statusCode = 405; return res.end('Method Not Allowed'); }\n  try { const args = Array.isArray(req.body) ? req.body : JSON.parse(req.body || '[]'); const result = await %s(...args); res.setHeader('content-type', 'application/json'); res.end(JSON.stringify(result ?? null)); }\n  catch (err) { res.statusCode = 500; res.end(String(err)); }\n}\n",
			act.Name, filepath.ToSlash(act.SourceFile), act.Name,
		)
		actEntry := filepath.Join(app.StageDir, act.ID+".mjs")
		if err := os.WriteFile(actEntry, []byte(wrapperSrc), 0o644); err != nil {
			report(lbl, true)
			return out, nccerr.Wrap(nccerr.CodeBundle, "bundle", actEntry, err)
		}
		actRes := api.Build(api.BuildOptions{
			EntryPoints: []string{actEntry},
			Outfile:     filepath.Join(funcDir, "index.mjs"),
			Bundle:      true,
			Format:      api.FormatESModule,
			Platform:    api.PlatformNode,
			Target:      api.ES2022,
			NodePaths:   nodePaths,
			Alias:       serverAliases,
			Plugins:     serverPlugins,
			Write:       true,
		})
		report(lbl, true)
		if len(actRes.Errors) > 0 {
			return out, fmt.Errorf("server action %s bundle error: %s", act.Name, actRes.Errors[0].Text)
		}
		actionIDs = append(actionIDs, act.ID)
	}

	// 4.5 Dynamic RSC Server Component Routes (`_rsc/rN.func/index.mjs`) — 5-worker pool
	var rscConfigs []vercel.RSCRouteConfig
	if nRSC := len(app.RSCRoutes); nRSC > 0 {
		origTSAliases := loadTSConfigAliases(g.ProjectDir, g.ScanRoot, g.ScanRoot)
		rscAliases := map[string]string{
			"@native-next/rsc":          app.RSCServerPath,
			"@native-next/rsc-server":   app.RSCServerPath,
			"@native-next/server":       app.NextServerPath,
			"@native-next/next":         app.ShimsPath,
			"@native-next/runtime":      app.RuntimePath,
			"@native-next/react-compat": app.RSCServerPath,
			"react":                     app.RSCServerPath,
			"react-dom":                 app.RSCServerPath,
			"react-dom/client":          app.RSCServerPath,
			"react-dom/server":          app.RSCServerPath,
			"react-dom/static":          app.RSCServerPath,
			"react/jsx-runtime":         app.RSCServerPath,
			"react/jsx-dev-runtime":     app.RSCServerPath,
			"react/compiler-runtime":    app.RSCServerPath,
			"next/server":               app.NextServerPath,
			"next/headers":              app.NextServerPath,
			"next/cache":                app.NextServerPath,
			"next/navigation":           app.NextServerPath,
		}
		for k, v := range origTSAliases {
			rscAliases[k] = v
		}
		if g.NextConfig != nil {
			for k, v := range g.NextConfig.ResolveAliases {
				rscAliases[k] = v
			}
		}
		rscPlugins := []api.Plugin{
			markerModulesPlugin(),
			cssEmptyPlugin(),
			useCachePlugin(),
			ssgGoogleFontPlugin(),
			rscNextShimsPlugin(),
			rscClientBoundaryPlugin(g, app.IslandIDs, origTSAliases),
			tsPathAliasPlugin(origTSAliases),
		}

		rscConfigs = make([]vercel.RSCRouteConfig, nRSC)
		rscErrs := make([]error, nRSC)
		jobs := make(chan int, nRSC)
		for i := range app.RSCRoutes {
			jobs <- i
		}
		close(jobs)
		workers := 5
		if nRSC < workers {
			workers = nRSC
		}
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range jobs {
					rr := app.RSCRoutes[idx]
					lbl := "rsc " + rr.URLPath
					report(lbl, false)
					funcDir, ferr := vercel.WriteRSCFuncConfig(app.OutDir, rr.ID)
					if ferr != nil {
						rscErrs[idx] = nccerr.Wrap(nccerr.CodeBundle, "bundle", rr.ID, ferr)
						report(lbl, true)
						continue
					}
					var wb strings.Builder
					wb.WriteString(`import { renderRSCRoute } from "@native-next/rsc-server";` + "\n")
					wb.WriteString(fmt.Sprintf("import * as PageMod from %q;\n", filepath.ToSlash(rr.PageFile)))
					var layoutVars []string
					for li, lf := range rr.Layouts {
						v := fmt.Sprintf("Layout%d", li)
						wb.WriteString(fmt.Sprintf("import %s from %q;\n", v, filepath.ToSlash(lf)))
						layoutVars = append(layoutVars, v)
					}
					var slotEntries []string
					for sName, sFile := range rr.ParallelSlots {
						v := fmt.Sprintf("Slot_%s", sName)
						wb.WriteString(fmt.Sprintf("import %s from %q;\n", v, filepath.ToSlash(sFile)))
						slotEntries = append(slotEntries, fmt.Sprintf("%q: %s", sName, v))
					}
					title := rr.Title
					if title == "" {
						title = tr.RootTitle
					}
					if title == "" {
						title = "Native Next App"
					}
					wb.WriteString(fmt.Sprintf(`
export const generateStaticParams = PageMod.generateStaticParams;
export async function GET(req, ctx) {
  const url = new URL(req.url, "http://localhost");
  const searchParams = {};
  for (const [k, v] of url.searchParams.entries()) {
    if (k === "__nn_data") continue;
    searchParams[k] = v;
  }
  const accept = req.headers.get("accept") || "";
  const dataMode = url.searchParams.get("__nn_data") === "1" || accept.includes("application/vnd.nn+json");
  const params = ctx && ctx.params ? await ctx.params : {};
  return renderRSCRoute({
    Layouts: [%s],
    Page: PageMod.default,
    Slots: {%s},
    generateMetadata: PageMod.generateMetadata,
    metadata: PageMod.metadata,
    params,
    searchParams,
    entryJS: %q,
    entryCSS: %q,
    fontPreloads: %s,
    modulePreloads: %s,
    title: %q,
    dataMode,
  });
}
`, strings.Join(layoutVars, ", "), strings.Join(slotEntries, ", "), entryJS, entryCSS, string(fontPreloadsJSON), string(modulePreloadsJSON), title))

					rscEntry := filepath.Join(app.StageDir, "_rsc_"+rr.ID+".mjs")
					if werr := os.WriteFile(rscEntry, []byte(wb.String()), 0o644); werr != nil {
						rscErrs[idx] = nccerr.Wrap(nccerr.CodeBundle, "bundle", rscEntry, werr)
						report(lbl, true)
						continue
					}
					outFile := filepath.Join(funcDir, "index.mjs")
					rscRes := api.Build(api.BuildOptions{
						EntryPoints: []string{rscEntry},
						Outfile:     outFile,
						Bundle:      true,
						Format:      api.FormatESModule,
						Platform:    api.PlatformNode,
						Conditions:  []string{"react-server"},
						Target:      api.ES2022,
						JSX:         api.JSXAutomatic,
						NodePaths:   nodePaths,
						Alias:       rscAliases,
						Plugins:     rscPlugins,
						Loader: map[string]api.Loader{
							".svg":   api.LoaderDataURL,
							".png":   api.LoaderDataURL,
							".jpg":   api.LoaderDataURL,
							".jpeg":  api.LoaderDataURL,
							".webp":  api.LoaderDataURL,
							".gif":   api.LoaderDataURL,
							".avif":  api.LoaderDataURL,
							".ico":   api.LoaderDataURL,
							".woff2": api.LoaderDataURL,
							".woff":  api.LoaderDataURL,
						},
						Write: true,
					})
					if len(rscRes.Errors) > 0 {
						rscErrs[idx] = fmt.Errorf("RSC route %s bundle error%s", rr.URLPath, formatBundleErrors(rscRes.Errors))
						report(lbl, true)
						continue
					}
					if len(rr.ParamNames) > 0 {
						prerenderStaticParams(outFile, rr.URLPath, app.StaticDir)
					}
					rscConfigs[idx] = vercel.RSCRouteConfig{
						ID:         rr.ID,
						URLPath:    rr.URLPath,
						Regex:      rr.Regex,
						ParamNames: rr.ParamNames,
					}
					report(lbl, true)
				}
			}()
		}
		wg.Wait()
		for _, rerr := range rscErrs {
			if rerr != nil {
				return out, rerr
			}
		}
	}

	// 5. Dynamic metadata (`robots.ts` / `sitemap.ts`)
	var dynamicMetaRoutes []vercel.RouteRule
	for _, mf := range g.Manifest.MetadataFiles {
		base := filepath.Base(mf)
		ext := strings.ToLower(filepath.Ext(mf))
		if ext != ".ts" && ext != ".js" {
			continue
		}
		stem := strings.TrimSuffix(base, ext)
		urlPath, contentType := "/"+stem+".xml", "application/xml"
		if stem == "robots" {
			urlPath, contentType = "/robots.txt", "text/plain"
		} else if stem != "sitemap" {
			continue
		}
		funcDir, err := vercel.WriteActionFuncConfig(app.OutDir, "meta_"+stem)
		if err != nil {
			return out, nccerr.Wrap(nccerr.CodeBundle, "bundle", base, err)
		}
		wrapper := fmt.Sprintf("import fn from %q;\nexport default async function handler(req, res) { const out = await fn(); res.setHeader('content-type', %q); res.end(typeof out === 'string' ? out : JSON.stringify(out)); }\n", filepath.ToSlash(mf), contentType)
		entry := filepath.Join(app.StageDir, "meta_"+stem+".mjs")
		if err := os.WriteFile(entry, []byte(wrapper), 0o644); err != nil {
			return out, nccerr.Wrap(nccerr.CodeBundle, "bundle", entry, err)
		}
		mRes := api.Build(api.BuildOptions{
			EntryPoints: []string{entry},
			Outfile:     filepath.Join(funcDir, "index.mjs"),
			Bundle:      true,
			Format:      api.FormatESModule,
			Platform:    api.PlatformNode,
			Target:      api.ES2022,
			Write:       true,
		})
		if len(mRes.Errors) > 0 {
			return out, fmt.Errorf("metadata %s bundle error: %s", base, mRes.Errors[0].Text)
		}
		dynamicMetaRoutes = append(dynamicMetaRoutes, vercel.RouteRule{
			Src:  "^" + urlPath + "$",
			Dest: "/_nn_action/meta_" + stem,
		})
	}

	// 6. Write pre-rendered HTML pages with final hashed entry JS & CSS URLs
	report("static HTML shells", false)
	origTSAliasesSSG := loadTSConfigAliases(g.ProjectDir, g.ScanRoot, g.ScanRoot)
	ssgRendered := prerenderStaticRoutes(g, tr, app, entryJS, entryCSS, fontPreloads, modulePreloads, origTSAliasesSSG)
	wroteIndex := ssgRendered["/"]
	for _, h := range tr.StaticHTML {
		if g.ServerRoutes[h.RoutePath] || ssgRendered[h.RoutePath] {
			continue
		}
		if h.RoutePath == "/" {
			wroteIndex = true
		}
		if err := vercel.WriteShellHTML(app.StaticDir, h.RelFile, h.RoutePath, tr.RootTitle, tr.RootDesc, entryJS, entryCSS, h.BodyHTML, fontPreloads...); err != nil {
			report("static HTML shells", true)
			return out, nccerr.Wrap(nccerr.CodeBundle, "bundle", h.RelFile, err)
		}
	}
	if !wroteIndex {
		if err := vercel.WriteShellHTML(app.StaticDir, "index.html", "", tr.RootTitle, tr.RootDesc, entryJS, entryCSS, "", fontPreloads...); err != nil {
			report("static HTML shells", true)
			return out, nccerr.Wrap(nccerr.CodeBundle, "bundle", "index.html", err)
		}
	}
	report("static HTML shells", true)

	// 7. Write `.vercel/output/config.json` (Build Output API v3) without mutating g.NextConfig
	report("config.json", false)
	var nextCfg vercel.NextConfigRules
	if g.NextConfig != nil {
		nextCfg = *g.NextConfig
		nextCfg.Rewrites = slices.Clone(g.NextConfig.Rewrites)
	}
	if len(dynamicMetaRoutes) > 0 {
		nextCfg.Rewrites = append(nextCfg.Rewrites, dynamicMetaRoutes...)
	}
	if err := vercel.WriteConfig(app.OutDir, g.Manifest, actionIDs, &nextCfg, rscConfigs...); err != nil {
		report("config.json", true)
		return out, nccerr.Wrap(nccerr.CodeBundle, "bundle", "write config.json", err)
	}
	report("config.json", true)
	return out, nil
}

func loadTSConfigAliases(projectDir, srcRoot, srcStage string) map[string]string {
	aliases := map[string]string{}
	raw, err := os.ReadFile(filepath.Join(projectDir, "tsconfig.json"))
	if err != nil {
		return aliases
	}
	// Official JSONC -> JSON conversion (preserves // inside strings and handles trailing commas).
	cleaned := jsonc.ToJSON(raw)
	var cfg tsConfigJSON
	if err := json.Unmarshal(cleaned, &cfg); err != nil {
		return aliases
	}
	base := projectDir
	if cfg.CompilerOptions.BaseURL != "" {
		base = filepath.Join(projectDir, filepath.FromSlash(cfg.CompilerOptions.BaseURL))
	}
	for pattern, targets := range cfg.CompilerOptions.Paths {
		if len(targets) == 0 {
			continue
		}
		key := strings.TrimSuffix(strings.TrimSuffix(pattern, "*"), "/")
		target := strings.TrimSuffix(strings.TrimSuffix(targets[0], "*"), "/")
		if key == "" {
			continue
		}
		absTarget := filepath.Join(base, filepath.FromSlash(target))
		if rel, err := filepath.Rel(srcRoot, absTarget); err == nil && !strings.HasPrefix(rel, "..") {
			aliases[key] = filepath.Join(srcStage, rel)
		} else {
			aliases[key] = absTarget
		}
	}
	return aliases
}

func formatBundleErrors(errs []api.Message) string {
	const limit = 10
	n := len(errs)
	if n > limit {
		n = limit
	}
	var b strings.Builder
	if len(errs) == 1 {
		e := errs[0]
		if e.Location != nil {
			fmt.Fprintf(&b, " at %s:%d:%d", e.Location.File, e.Location.Line, e.Location.Column)
		}
		fmt.Fprintf(&b, ": %s", e.Text)
		return b.String()
	}
	fmt.Fprintf(&b, " (%d errors):\n", len(errs))
	for i := 0; i < n; i++ {
		e := errs[i]
		loc := ""
		if e.Location != nil {
			loc = fmt.Sprintf(" at %s:%d:%d", e.Location.File, e.Location.Line, e.Location.Column)
		}
		fmt.Fprintf(&b, "  [%d]%s: %s\n", i+1, loc, e.Text)
	}
	if len(errs) > limit {
		fmt.Fprintf(&b, "  ... and %d more", len(errs)-limit)
	}
	return strings.TrimRight(b.String(), "\n")
}

// markerModulesPlugin resolves Next.js build-time marker packages ("server-only", "client-only")
// to empty virtual modules so esbuild never fails on boundary guard imports.
func markerModulesPlugin() api.Plugin {
	return api.Plugin{
		Name: "nn-marker-modules",
		Setup: func(b api.PluginBuild) {
			b.OnResolve(api.OnResolveOptions{Filter: `^(server-only|client-only)$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				return api.OnResolveResult{Path: args.Path, Namespace: "nn-empty"}, nil
			})
			b.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "nn-empty"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				empty := ""
				return api.OnLoadResult{Contents: &empty, Loader: api.LoaderJS}, nil
			})
		},
	}
}

// cssEmptyPlugin stubs CSS imports during server-side RSC bundling so Node/Bun/Deno
// never tries to execute stylesheets imported by Server Component layouts.
func cssEmptyPlugin() api.Plugin {
	return api.Plugin{
		Name: "nn-server-css-empty",
		Setup: func(b api.PluginBuild) {
			b.OnResolve(api.OnResolveOptions{Filter: `\.css$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				return api.OnResolveResult{Path: args.Path, Namespace: "nn-server-css"}, nil
			})
			b.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "nn-server-css"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				body := "export default {};\n"
				return api.OnLoadResult{Contents: &body, Loader: api.LoaderJS}, nil
			})
		},
	}
}

// rscNextShimsPlugin resolves Next.js client/font modules (`next/link`, `next/image`,
// `next/font/*`, `next/script`, `next/dynamic`) inside RSC server bundles with their
// exact default exports backed by `@native-next/rsc-server` (zero DOM dependency).
func rscNextShimsPlugin() api.Plugin {
	return api.Plugin{
		Name: "nn-rsc-next-shims",
		Setup: func(b api.PluginBuild) {
			b.OnResolve(api.OnResolveOptions{Filter: `^next/(link|image|script|dynamic|font/local|font/google)$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				return api.OnResolveResult{Path: args.Path, Namespace: "nn-rsc-next"}, nil
			})
			b.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "nn-rsc-next"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				var code string
				switch args.Path {
				case "next/link":
					code = `export { Link as default, Link } from "@native-next/rsc-server";`
				case "next/image":
					code = `export { Image as default, Image } from "@native-next/rsc-server";`
				case "next/script":
					code = `export { Script as default, Script } from "@native-next/rsc-server";`
				case "next/dynamic":
					code = `export { dynamic as default, dynamic } from "@native-next/rsc-server";`
				case "next/font/local":
					code = `export { localFont as default, localFont } from "@native-next/rsc-server";`
				case "next/font/google":
					code = `export { googleFont as default, googleFont } from "@native-next/rsc-server";`
				}
				return api.OnLoadResult{Contents: &code, Loader: api.LoaderJS}, nil
			})
		},
	}
}

// rscClientBoundaryPlugin intercepts imports to `"use client"` modules during server RSC
// bundling and replaces them with lightweight `__nnIsland(id, exportName)` stubs.
func rscClientBoundaryPlugin(g *understand.ProjectGraph, islandIDs map[string]string, aliases map[string]string) api.Plugin {
	return api.Plugin{
		Name: "nn-rsc-client-boundary",
		Setup: func(b api.PluginBuild) {
			b.OnResolve(api.OnResolveOptions{Filter: `.*`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				if args.Namespace == "nn-island" || args.Importer == "" {
					return api.OnResolveResult{}, nil
				}
				var base string
				if strings.HasPrefix(args.Path, ".") {
					base = filepath.Join(args.ResolveDir, filepath.FromSlash(args.Path))
				} else if filepath.IsAbs(filepath.FromSlash(args.Path)) {
					base = filepath.FromSlash(args.Path)
				} else if strings.HasPrefix(args.Path, "@") || strings.HasPrefix(args.Path, "~") {
					for prefix, targetDir := range aliases {
						if (!strings.HasPrefix(prefix, "@") && !strings.HasPrefix(prefix, "~")) || prefix == "@native-next" {
							continue
						}
						if args.Path == prefix || strings.HasPrefix(args.Path, prefix+"/") {
							sub := strings.TrimPrefix(strings.TrimPrefix(args.Path, prefix), "/")
							base = filepath.Join(targetDir, filepath.FromSlash(sub))
							break
						}
					}
				}
				if base == "" {
					return api.OnResolveResult{}, nil
				}
				base = filepath.Clean(base)
				for _, cand := range []string{
					base, base + ".tsx", base + ".ts", base + ".jsx", base + ".js",
					filepath.Join(base, "index.tsx"), filepath.Join(base, "index.ts"),
					filepath.Join(base, "index.jsx"), filepath.Join(base, "index.js"),
				} {
					if g.ClientBoundaries[cand] {
						if _, ok := islandIDs[cand]; ok {
							return api.OnResolveResult{Path: cand, Namespace: "nn-island"}, nil
						}
					}
				}
				return api.OnResolveResult{}, nil
			})
			b.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "nn-island"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				id := islandIDs[args.Path]
				exp := g.ClientExports[args.Path]
				var sb strings.Builder
				sb.WriteString(`import { __nnIsland } from "@native-next/rsc-server";` + "\n")
				if exp.HasDefault || len(exp.Named) == 0 {
					sb.WriteString(fmt.Sprintf("export default __nnIsland(%q, \"default\");\n", id))
				}
				for _, name := range exp.Named {
					sb.WriteString(fmt.Sprintf("export const %s = __nnIsland(%q, %q);\n", name, id, name))
				}
				code := sb.String()
				return api.OnLoadResult{Contents: &code, Loader: api.LoaderJS}, nil
			})
		},
	}
}

func tsPathAliasPlugin(aliases map[string]string) api.Plugin {
	return api.Plugin{
		Name: "nn-tsconfig-paths",
		Setup: func(b api.PluginBuild) {
			// Redirect relative & aliased `*.module.css` imports to the generated `.module.css.js` class-map wrapper.
			b.OnResolve(api.OnResolveOptions{Filter: `\.module\.css$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				if args.Importer == "" || strings.HasSuffix(args.Importer, ".module.css.js") {
					return api.OnResolveResult{}, nil
				}
				var cand string
				if strings.HasPrefix(args.Path, ".") {
					cand = filepath.Join(filepath.Dir(args.Importer), filepath.FromSlash(args.Path)) + ".js"
				} else {
					for prefix, targetDir := range aliases {
						if args.Path == prefix || strings.HasPrefix(args.Path, prefix+"/") {
							sub := strings.TrimPrefix(strings.TrimPrefix(args.Path, prefix), "/")
							cand = filepath.Join(targetDir, filepath.FromSlash(sub)) + ".js"
							break
						}
					}
				}
				if cand != "" {
					if info, err := os.Stat(cand); err == nil && !info.IsDir() {
						return api.OnResolveResult{Path: cand}, nil
					}
				}
				return api.OnResolveResult{}, nil
			})
			b.OnResolve(api.OnResolveOptions{Filter: `^[@~]`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				for prefix, targetDir := range aliases {
					if (!strings.HasPrefix(prefix, "@") && !strings.HasPrefix(prefix, "~")) || prefix == "@native-next" {
						continue
					}
					if args.Path == prefix || strings.HasPrefix(args.Path, prefix+"/") {
						sub := strings.TrimPrefix(strings.TrimPrefix(args.Path, prefix), "/")
						base := filepath.Join(targetDir, filepath.FromSlash(sub))
						for _, cand := range []string{
							base, base + ".js", base + ".mjs", base + ".ts", base + ".tsx", base + ".css",
							filepath.Join(base, "index.js"), filepath.Join(base, "index.ts"), filepath.Join(base, "index.tsx"),
						} {
							if info, err := os.Stat(cand); err == nil && !info.IsDir() {
								return api.OnResolveResult{Path: cand}, nil
							}
						}
					}
				}
				return api.OnResolveResult{}, nil
			})
		},
	}
}
