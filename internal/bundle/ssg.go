package bundle

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/evanw/esbuild/pkg/api"
	tsshim "github.com/microsoft/TypeScript/tsc/shim"
	"github.com/mayukh/native-next/internal/bundle/vercel"
	"github.com/mayukh/native-next/internal/construct"
	"github.com/mayukh/native-next/internal/transform"
	"github.com/mayukh/native-next/internal/understand"
)

// prerenderStaticRoutes executes all static (non-dynamic, non-RSC) routes once at compile time
// in Node.js using `rsc_server.js` so `static/<route>/index.html` contains 100% complete raw HTML
// with `<nn-h>` markers around interactive `"use client"` boundaries for zero-template hydration.
func prerenderStaticRoutes(
	g *understand.ProjectGraph,
	tr *transform.Result,
	app *construct.App,
	entryJS, entryCSS string,
	fontPreloads []vercel.FontPreload,
	modulePreloads []string,
	origTSAliases map[string]string,
) map[string]bool {
	rendered := map[string]bool{}
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		return rendered
	}

	type ssgRoute struct {
		URLPath string
		RelFile string
		Page    string
		Layouts []string
		Slots   map[string]string
		Title   string
	}
	var routes []ssgRoute
	for _, r := range g.Manifest.Routes {
		if r.IsDynamic || r.IsIntercept || g.ServerRoutes[r.URLPath] {
			continue
		}
		relFile := "index.html"
		if r.URLPath != "/" {
			relFile = strings.TrimPrefix(r.URLPath, "/") + "/index.html"
		}
		title := tr.RootTitle
		if pm := g.Modules[r.PageFile]; pm != nil && pm.Title != "" {
			title = pm.Title
		}
		routes = append(routes, ssgRoute{
			URLPath: r.URLPath,
			RelFile: relFile,
			Page:    r.PageFile,
			Layouts: r.Layouts,
			Slots:   r.ParallelSlots,
			Title:   title,
		})
	}
	if len(routes) == 0 {
		return rendered
	}

	fontPreloadsJSON, _ := json.Marshal(fontPreloads)
	if len(fontPreloads) == 0 {
		fontPreloadsJSON = []byte("[]")
	}
	modulePreloadsJSON, _ := json.Marshal(modulePreloads)
	if len(modulePreloads) == 0 {
		modulePreloadsJSON = []byte("[]")
	}

	var sb strings.Builder
	sb.WriteString("import fs from \"node:fs\";\n")
	sb.WriteString("import path from \"node:path\";\n")
	sb.WriteString("import { renderStaticPage } from \"@native-next/rsc\";\n")
	for i, sr := range routes {
		sb.WriteString(fmt.Sprintf("import * as _PageMod%d from %q;\n", i, filepath.ToSlash(sr.Page)))
		for j, lf := range sr.Layouts {
			sb.WriteString(fmt.Sprintf("import _Layout%d_%d from %q;\n", i, j, filepath.ToSlash(lf)))
		}
		si := 0
		for _, sf := range sr.Slots {
			sb.WriteString(fmt.Sprintf("import _Slot%d_%d from %q;\n", i, si, filepath.ToSlash(sf)))
			si++
		}
	}
	sb.WriteString(fmt.Sprintf("const _staticDir = %q;\n", filepath.ToSlash(app.StaticDir)))
	sb.WriteString(fmt.Sprintf("const _entryJS = %q;\n", entryJS))
	sb.WriteString(fmt.Sprintf("const _entryCSS = %q;\n", entryCSS))
	sb.WriteString(fmt.Sprintf("const _fontPreloads = %s;\n", string(fontPreloadsJSON)))
	sb.WriteString(fmt.Sprintf("const _modulePreloads = %s;\n", string(modulePreloadsJSON)))
	sb.WriteString(fmt.Sprintf("const _rootDesc = %q;\n", tr.RootDesc))
	sb.WriteString("const _ok = [];\n")
	for i, sr := range routes {
		var lNames []string
		for j := range sr.Layouts {
			lNames = append(lNames, fmt.Sprintf("_Layout%d_%d", i, j))
		}
		var slotPairs []string
		si := 0
		for sName := range sr.Slots {
			slotPairs = append(slotPairs, fmt.Sprintf("%q: _Slot%d_%d", sName, i, si))
			si++
		}
		sb.WriteString("try {\n")
		sb.WriteString(fmt.Sprintf("  const _res = await renderStaticPage({\n"))
		sb.WriteString(fmt.Sprintf("    urlPath: %q,\n", sr.URLPath))
		sb.WriteString(fmt.Sprintf("    Layouts: [%s],\n", strings.Join(lNames, ", ")))
		sb.WriteString(fmt.Sprintf("    Page: _PageMod%d.default,\n", i))
		sb.WriteString(fmt.Sprintf("    Slots: {%s},\n", strings.Join(slotPairs, ", ")))
		sb.WriteString(fmt.Sprintf("    metadata: _PageMod%d.metadata,\n", i))
		sb.WriteString("    entryJS: _entryJS,\n")
		sb.WriteString("    entryCSS: _entryCSS,\n")
		sb.WriteString("    fontPreloads: _fontPreloads,\n")
		sb.WriteString("    modulePreloads: _modulePreloads,\n")
		sb.WriteString(fmt.Sprintf("    title: %q,\n", sr.Title))
		sb.WriteString("    desc: _rootDesc,\n")
		sb.WriteString("  });\n")
		sb.WriteString(fmt.Sprintf("  const _out = path.join(_staticDir, %q);\n", sr.RelFile))
		sb.WriteString("  fs.mkdirSync(path.dirname(_out), { recursive: true });\n")
		sb.WriteString("  fs.writeFileSync(_out, _res.html, \"utf8\");\n")
		sb.WriteString(fmt.Sprintf("  _ok.push(%q);\n", sr.URLPath))
		sb.WriteString("} catch (err) { console.error('[nat ssg route err]', err); }\n")
	}
	sb.WriteString("process.stdout.write(JSON.stringify(_ok));\n")

	runnerSrc := filepath.Join(app.StageDir, "_ssg_runner.mjs")
	runnerOut := filepath.Join(app.StageDir, "_ssg_runner.bundle.mjs")
	if err := os.WriteFile(runnerSrc, []byte(sb.String()), 0o644); err != nil {
		return rendered
	}

	ssgAliases := map[string]string{
		"@native-next/rsc":      app.RSCServerPath,
		"@native-next/server":   app.NextServerPath,
		"@native-next/next":     app.RSCServerPath,
		"react":                 app.RSCServerPath,
		"react-dom":             app.RSCServerPath,
		"react-dom/client":      app.RSCServerPath,
		"react-dom/server":       app.RSCServerPath,
		"react-dom/static":       app.RSCServerPath,
		"react/jsx-runtime":      app.RSCServerPath,
		"react/jsx-dev-runtime":  app.RSCServerPath,
		"react/compiler-runtime": app.RSCServerPath,
		"next/server":           app.NextServerPath,
		"next/headers":          app.NextServerPath,
		"next/cache":            app.NextServerPath,
		"next/navigation":       app.RSCServerPath,
	}
	for k, v := range origTSAliases {
		ssgAliases[k] = v
	}

	res := api.Build(api.BuildOptions{
		EntryPoints: []string{runnerSrc},
		Outfile:     runnerOut,
		Bundle:      true,
		Format:      api.FormatESModule,
		Platform:    api.PlatformNode,
		Target:      api.ES2022,
		JSX:         api.JSXAutomatic,
		Write:       true,
		NodePaths:   []string{filepath.Join(g.ProjectDir, "node_modules")},
		Alias:       ssgAliases,
		Plugins: []api.Plugin{
			ssgCSSNoopPlugin(),
			ssgNextShimsPlugin(),
			ssgGoogleFontPlugin(),
			ssgClientHydrationPlugin(g, app.IslandIDs, origTSAliases),
			tsPathAliasPlugin(origTSAliases),
		},
	})
	if len(res.Errors) > 0 {
		fmt.Fprintf(os.Stderr, "[nat ssg] bundle error: %s\n", res.Errors[0].Text)
		return rendered
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, nodeBin, runnerOut)
	cmd.Dir = g.ProjectDir
	outBytes, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			fmt.Fprintf(os.Stderr, "[nat ssg] node error: %s\n", string(ee.Stderr))
		} else {
			fmt.Fprintf(os.Stderr, "[nat ssg] exec error: %v\n", err)
		}
		return rendered
	}
	var okRoutes []string
	if json.Unmarshal(outBytes, &okRoutes) == nil {
		for _, r := range okRoutes {
			rendered[r] = true
		}
	}
	return rendered
}

func ssgNextShimsPlugin() api.Plugin {
	return api.Plugin{
		Name: "nn-ssg-next-shims",
		Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: `^next/(link|image|script|dynamic|font/local)$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				return api.OnResolveResult{
					Path:      args.Path,
					Namespace: "nn-ssg-next",
				}, nil
			})
			build.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "nn-ssg-next"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				var code string
				switch args.Path {
				case "next/link":
					code = `export { Link as default, Link } from "@native-next/rsc";`
				case "next/image":
					code = `export { Image as default, Image } from "@native-next/rsc";`
				case "next/script":
					code = `export { Script as default, Script } from "@native-next/rsc";`
				case "next/dynamic":
					code = `export { dynamic as default, dynamic } from "@native-next/rsc";`
				case "next/font/local":
					code = `export { localFont as default, localFont } from "@native-next/rsc";`
				}
				return api.OnLoadResult{Contents: &code, Loader: api.LoaderJS}, nil
			})
		},
	}
}

func ssgGoogleFontPlugin() api.Plugin {
	return api.Plugin{
		Name: "nn-ssg-google-fonts",
		Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: `^next/font/google$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				return api.OnResolveResult{
					Path:      args.Importer,
					Namespace: "nn-ssg-gfont",
				}, nil
			})
			build.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "nn-ssg-gfont"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				var sb strings.Builder
				sb.WriteString("import { googleFont } from \"@native-next/rsc\";\nexport default googleFont;\n")
				if raw, err := os.ReadFile(args.Path); err == nil {
					sf := tsshim.ParseFile(args.Path, string(raw))
					seen := map[string]bool{}
					for _, imp := range tsshim.ExtractImports(sf) {
						if imp.Specifier != "next/font/google" {
							continue
						}
						for _, nb := range imp.Named {
							if nb.Imported != "" && !seen[nb.Imported] {
								seen[nb.Imported] = true
								family := strings.ReplaceAll(nb.Imported, "_", " ")
								sb.WriteString(fmt.Sprintf("export const %s = (opts) => googleFont({ family: %q, ...(opts || {}) });\n", nb.Imported, family))
							}
						}
					}
				}
				code := sb.String()
				return api.OnLoadResult{Contents: &code, Loader: api.LoaderJS}, nil
			})
		},
	}
}

func ssgCSSNoopPlugin() api.Plugin {
	return api.Plugin{
		Name: "nn-ssg-css-noop",
		Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: `\.css$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				return api.OnResolveResult{Path: args.Path, Namespace: "nn-ssg-css"}, nil
			})
			build.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "nn-ssg-css"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				code := "export default {};"
				return api.OnLoadResult{Contents: &code, Loader: api.LoaderJS}, nil
			})
		},
	}
}

// ssgClientHydrationPlugin intercepts imports of `"use client"` boundary modules during SSG,
// loads the real component so it renders full initial raw HTML, and wraps its exports in
// `__nnStaticIsland(id, exportName, RealComp)` for `<nn-h>` in-place hydration on the client.
func ssgClientHydrationPlugin(g *understand.ProjectGraph, islandIDs map[string]string, origAliases map[string]string) api.Plugin {
	return api.Plugin{
		Name: "nn-ssg-client-islands",
		Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: `.*`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				if args.Namespace == "nn-ssg-island" {
					// Bypass query to load the real client module file directly.
					if strings.HasSuffix(args.Path, "?__nn_ssg_real") {
						return api.OnResolveResult{
							Path: strings.TrimSuffix(args.Path, "?__nn_ssg_real"),
						}, nil
					}
					return api.OnResolveResult{}, nil
				}
				if strings.HasPrefix(args.Path, "@native-next/") || strings.HasPrefix(args.Path, "node:") {
					return api.OnResolveResult{}, nil
				}
				var base string
				if strings.HasPrefix(args.Path, ".") && args.ResolveDir != "" {
					base = filepath.Join(args.ResolveDir, filepath.FromSlash(args.Path))
				} else {
					for prefix, target := range origAliases {
						if args.Path == prefix {
							base = target
							break
						}
						if strings.HasPrefix(args.Path, prefix+"/") {
							base = filepath.Join(target, filepath.FromSlash(strings.TrimPrefix(args.Path, prefix+"/")))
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
					if _, ok := islandIDs[cand]; ok {
						return api.OnResolveResult{
							Path:      cand,
							Namespace: "nn-ssg-island",
						}, nil
					}
				}
				return api.OnResolveResult{}, nil
			})
			build.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "nn-ssg-island"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				id := islandIDs[args.Path]
				info := g.ClientExports[args.Path]
				realSpec := filepath.ToSlash(args.Path) + "?__nn_ssg_real"
				var sb strings.Builder
				sb.WriteString("import { __nnStaticIsland } from \"@native-next/rsc\";\n")
				sb.WriteString(fmt.Sprintf("import * as _Real from %q;\n", realSpec))
				if info.HasDefault {
					sb.WriteString(fmt.Sprintf("export default __nnStaticIsland(%q, \"default\", _Real.default);\n", id))
				}
				for _, name := range info.Named {
					if name == "default" {
						continue
					}
					sb.WriteString(fmt.Sprintf("export const %s = __nnStaticIsland(%q, %q, _Real.%s);\n", name, id, name, name))
				}
				code := sb.String()
				return api.OnLoadResult{
					Contents: &code,
					Loader:   api.LoaderJS,
				}, nil
			})
		},
	}
}
