package construct

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	nccerr "github.com/mayukh/native-next/internal/errors"
	"github.com/mayukh/native-next/internal/construct/runtime"
	"github.com/mayukh/native-next/internal/transform"
	"github.com/mayukh/native-next/internal/understand"
	tsshim "github.com/microsoft/TypeScript/tsc/shim"
	"github.com/tdewolff/parse/v2"
	csslex "github.com/tdewolff/parse/v2/css"
)

// RSCRouteSpec describes a dynamic Server Component route to be bundled
// exclusively as a server function (never imported into the client bundle).
type RSCRouteSpec struct {
	ID            string
	URLPath       string
	Regex         string
	ParamNames    []string
	PageFile      string
	Layouts       []string
	ParallelSlots map[string]string
	Title         string
}

// App holds the staged filesystem layout produced by Layer 3 (Construction).
type App struct {
	StageDir        string
	StageRoot       string
	AppStage        string
	OutDir          string
	StaticDir       string
	NNDir           string
	EntryPath       string
	RuntimePath     string
	ShimsPath       string
	ReactCompat     string
	JSXRuntimePath  string
	NextServerPath  string
	RSCServerPath   string
	CompiledPaths   map[string]string
	IslandIDs       map[string]string
	RSCRoutes       []RSCRouteSpec
	TypeDiagnostics []tsshim.TypeDiag
}

// Cleanup removes the temporary staging directory.
func (a *App) Cleanup() {
	if a != nil && a.StageDir != "" {
		_ = os.RemoveAll(a.StageDir)
	}
}

// Assemble lays out all transformed JS/CSS modules, embedded runtime/shims,
// route wrapper modules, entry.js, public/ assets, and static metadata files.
func Assemble(g *understand.ProjectGraph, tr *transform.Result) (app *App, err error) {
	return AssembleToWithProgress(g, tr, "", nil)
}

// AssembleTo behaves like Assemble, writing Vercel Build Output API v3 artifacts
// to outDir when non-empty (defaults to <projectDir>/.vercel/output).
func AssembleTo(g *understand.ProjectGraph, tr *transform.Result, outDir string) (app *App, err error) {
	return AssembleToWithProgress(g, tr, outDir, nil)
}

// AssembleToWithProgress behaves like AssembleTo while streaming non-blocking
// progress updates into the 5-spinner console reporter.
func AssembleToWithProgress(g *understand.ProjectGraph, tr *transform.Result, outDir string, onProgress func(stage, label string, done bool)) (app *App, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = nccerr.FromPanic(r)
		}
	}()
	report := func(label string, done bool) {
		if onProgress != nil {
			onProgress("construct", label, done)
		}
	}

	if outDir == "" {
		outDir = filepath.Join(g.ProjectDir, ".vercel", "output")
	} else if abs, absErr := filepath.Abs(outDir); absErr == nil {
		outDir = abs
	}
	staticDir := filepath.Join(outDir, "static")
	nnDir := filepath.Join(staticDir, "_nn")

	if err := os.RemoveAll(outDir); err != nil {
		return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", "clear output dir", err)
	}
	if err := os.MkdirAll(nnDir, 0o755); err != nil {
		return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", "mkdir static/_nn", err)
	}

	stageDir, err := os.MkdirTemp("", "nat-stage-*")
	if err != nil {
		return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", "create stage dir", err)
	}

	stageRoot := filepath.Join(stageDir, "app")
	if g.ScanRoot != g.Manifest.AppDir {
		stageRoot = filepath.Join(stageDir, "src")
	}
	appStage := stageRoot
	if g.ScanRoot != g.Manifest.AppDir {
		if rel, err := filepath.Rel(g.ScanRoot, g.Manifest.AppDir); err == nil {
			appStage = filepath.Join(stageRoot, rel)
		}
	}

	// 1. Write embedded runtime & shims
	report("runtime & shims", false)
	rtDir := filepath.Join(stageDir, "_runtime")
	if err := os.MkdirAll(rtDir, 0o755); err != nil {
		report("runtime & shims", true)
		return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", "mkdir _runtime", err)
	}
	app = &App{
		StageDir:       stageDir,
		StageRoot:      stageRoot,
		AppStage:       appStage,
		OutDir:         outDir,
		StaticDir:      staticDir,
		NNDir:          nnDir,
		RuntimePath:    filepath.Join(rtDir, "runtime.js"),
		ShimsPath:      filepath.Join(rtDir, "next_shims.js"),
		ReactCompat:    filepath.Join(rtDir, "react_compat.js"),
		JSXRuntimePath: filepath.Join(rtDir, "jsx_runtime.js"),
		NextServerPath: filepath.Join(rtDir, "next_server.js"),
		RSCServerPath:  filepath.Join(rtDir, "rsc_server.js"),
		CompiledPaths:  map[string]string{},
		IslandIDs:      map[string]string{},
	}
	writes := map[string]string{
		app.RuntimePath:    runtime.RuntimeJS,
		app.ShimsPath:      runtime.NextShimsJS,
		app.ReactCompat:    runtime.ReactCompatJS,
		app.JSXRuntimePath: runtime.JSXRuntimeJS,
		app.NextServerPath: runtime.NextServerJS,
		app.RSCServerPath:  runtime.RSCServerJS,
	}
	for dst, content := range writes {
		if err := os.WriteFile(dst, []byte(content), 0o644); err != nil {
			report("runtime & shims", true)
			return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", dst, err)
		}
	}
	report("runtime & shims", true)

	// 2. Write transformed TypeScript modules + strict ambient declarations
	ambientPath := filepath.Join(rtDir, "nat.d.ts")
	if err := os.WriteFile(ambientPath, []byte(nccAmbientDTS), 0o644); err != nil {
		return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", ambientPath, err)
	}
	stageTSConfig := filepath.Join(stageDir, "tsconfig.json")
	if err := os.WriteFile(stageTSConfig, []byte(`{"compilerOptions":{"strict":true,"noImplicitAny":true,"strictNullChecks":true,"noEmit":true,"skipLibCheck":true,"target":"ES2022","module":"ESNext","moduleResolution":"bundler"}}`), 0o644); err != nil {
		return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", stageTSConfig, err)
	}

	stagedTS := []string{ambientPath}
	for _, m := range tr.Modules {
		lbl := "stage " + filepath.ToSlash(m.RelJS)
		report(lbl, false)
		dst := filepath.Join(stageRoot, m.RelJS)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			report(lbl, true)
			return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", dst, err)
		}
		if err := os.WriteFile(dst, []byte(m.Code), 0o644); err != nil {
			report(lbl, true)
			return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", dst, err)
		}
		app.CompiledPaths[m.OrigPath] = dst
		if strings.HasSuffix(dst, ".ts") {
			stagedTS = append(stagedTS, dst)
		}
		report(lbl, true)
	}

	// Run Microsoft's official native Go TypeScript type checker in strict mode
	// across all transformed `.ts` modules before bundling.
	tcLabel := fmt.Sprintf("tsgo strict typecheck (%d files)", len(stagedTS)-1)
	report(tcLabel, false)
	app.TypeDiagnostics = tsshim.TypeCheckStrict(stageDir, stagedTS)
	report(tcLabel, true)

	// 3. Write scoped CSS Modules
	for _, c := range tr.CSS {
		lbl := "css-mod " + filepath.ToSlash(c.RelPath)
		report(lbl, false)
		cssDst := filepath.Join(stageRoot, c.RelPath)
		if err := os.MkdirAll(filepath.Dir(cssDst), 0o755); err != nil {
			report(lbl, true)
			return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", cssDst, err)
		}
		if err := os.WriteFile(cssDst, []byte(c.ScopedCSS), 0o644); err != nil {
			report(lbl, true)
			return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", cssDst, err)
		}
		if c.JSModule != "" {
			jsDst := cssDst + ".js"
			jsBody := fmt.Sprintf("import %q;\n%s", "./"+filepath.Base(cssDst), c.JSModule)
			if err := os.WriteFile(jsDst, []byte(jsBody), 0o644); err != nil {
				report(lbl, true)
				return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", jsDst, err)
			}
		}
		report(lbl, true)
	}

	// 4. Copy global CSS files (invoking Tailwind v4 CLI if detected)
	for _, cssPath := range g.CSSFiles {
		rel, _ := filepath.Rel(g.ScanRoot, cssPath)
		lbl := "css " + filepath.ToSlash(rel)
		report(lbl, false)
		dst := filepath.Join(stageRoot, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			report(lbl, true)
			return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", dst, err)
		}
		raw, readErr := os.ReadFile(cssPath)
		if readErr == nil && maybeCompileTailwind(g.ProjectDir, cssPath, dst, string(raw)) {
			report(lbl, true)
			continue
		}
		if err := copyFile(cssPath, dst); err != nil {
			report(lbl, true)
			return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", dst, err)
		}
		report(lbl, true)
	}

	// 5. Copy public/ assets & static metadata files
	if g.Manifest.PublicDir != "" {
		report("public/ static assets", false)
		if err := copyDir(g.Manifest.PublicDir, staticDir); err != nil {
			report("public/ static assets", true)
			return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", "copy public/", err)
		}
		report("public/ static assets", true)
	}
	for _, mf := range g.Manifest.MetadataFiles {
		ext := strings.ToLower(filepath.Ext(mf))
		if ext == ".ts" || ext == ".js" {
			continue
		}
		lbl := "metadata " + filepath.Base(mf)
		report(lbl, false)
		if err := copyFile(mf, filepath.Join(staticDir, filepath.Base(mf))); err != nil {
			report(lbl, true)
			return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", mf, err)
		}
		report(lbl, true)
	}

	// 6. Emit route wrappers & entry.js
	report("routes & entry.js", false)
	entryPath, err := writeEntryAndRoutes(app, g, tr.RootLayout)
	report("routes & entry.js", true)
	if err != nil {
		return nil, nccerr.Wrap(nccerr.CodeConstruct, "construct", "write entry/routes", err)
	}
	app.EntryPath = entryPath
	return app, nil
}

func writeEntryAndRoutes(app *App, g *understand.ProjectGraph, rootLayoutSrc string) (string, error) {
	wrappersDir := filepath.Join(app.StageDir, "_routes")
	if err := os.MkdirAll(wrappersDir, 0o755); err != nil {
		return "", err
	}
	m := g.Manifest

	// Assign deterministic island IDs for `"use client"` boundary modules:
	// - When RSC Server Routes exist, use `g.ServerClientEntries` (exact Server->Client boundaries).
	// - For static-only apps (SSG), use `g.ClientBoundaries` so interactive islands hydrate in-place
	//   via `document.querySelectorAll("nn-h")` without cloning `<template>` for static pages.
	islandsPath := ""
	islandSet := g.ServerClientEntries
	if len(islandSet) == 0 {
		islandSet = g.ClientBoundaries
	}
	if len(islandSet) > 0 {
		var cbPaths []string
		for p := range islandSet {
			if _, ok := app.CompiledPaths[p]; ok {
				cbPaths = append(cbPaths, p)
			}
		}
		sort.Strings(cbPaths)
		if len(cbPaths) > 0 {
			var ib strings.Builder
			ib.WriteString("export const islands = {\n")
			for idx, p := range cbPaths {
				id := fmt.Sprintf("c%d", idx)
				app.IslandIDs[p] = id
				importTarget := filepath.ToSlash(app.CompiledPaths[p])
				if usedSyms := g.ServerClientExports[p]; len(usedSyms) > 0 {
					hasWildcard := false
					for _, s := range usedSyms {
						if s == "*" {
							hasWildcard = true
							break
						}
					}
					if !hasWildcard {
						sorted := append([]string(nil), usedSyms...)
						sort.Strings(sorted)
						stubPath := filepath.Join(app.StageDir, "_isl_"+id+".js")
						stubCode := fmt.Sprintf("export { %s } from %q;\n", strings.Join(sorted, ", "), importTarget)
						if err := os.WriteFile(stubPath, []byte(stubCode), 0o644); err != nil {
							return "", err
						}
						importTarget = filepath.ToSlash(stubPath)
					}
				}
				ib.WriteString(fmt.Sprintf("  %q: () => import(%q),\n", id, importTarget))
			}
			ib.WriteString("};\n")
			islandsPath = filepath.Join(app.StageDir, "_islands.js")
			if err := os.WriteFile(islandsPath, []byte(ib.String()), 0o644); err != nil {
				return "", err
			}
		}
	}

	var routeEntries []string
	for i, r := range m.Routes {
		paramsJSON := "[]"
		if len(r.ParamNames) > 0 {
			quoted := make([]string, len(r.ParamNames))
			for j, p := range r.ParamNames {
				quoted[j] = fmt.Sprintf("%q", p)
			}
			paramsJSON = "[" + strings.Join(quoted, ", ") + "]"
		}

		// RSC Server Route: NEVER import server page/layout into the client bundle!
		// Route renders exclusively on the server and hydrates `"use client"` islands.
		if g.ServerRoutes[r.URLPath] && !r.IsIntercept {
			rscID := fmt.Sprintf("r%d", i)
			title := ""
			if pm := g.Modules[r.PageFile]; pm != nil && pm.Title != "" {
				title = pm.Title
			}
			app.RSCRoutes = append(app.RSCRoutes, RSCRouteSpec{
				ID:            rscID,
				URLPath:       r.URLPath,
				Regex:         r.Regex,
				ParamNames:    r.ParamNames,
				PageFile:      r.PageFile,
				Layouts:       r.Layouts,
				ParallelSlots: r.ParallelSlots,
				Title:         title,
			})
			routeEntries = append(routeEntries, fmt.Sprintf(
				`  { path: %q, pattern: %q, paramNames: %s, rsc: true }`,
				r.URLPath, r.Regex, paramsJSON,
			))
			continue
		}

		pageJS, ok := app.CompiledPaths[r.PageFile]
		if !ok {
			continue
		}
		wrapperPath := filepath.Join(wrappersDir, fmt.Sprintf("r%d.js", i))
		var b strings.Builder
		b.WriteString(`import { mount as _mount, callComp as _call } from "@native-next/runtime";` + "\n")
		b.WriteString(fmt.Sprintf("import Page from %q;\n", filepath.ToSlash(pageJS)))

		for ti, tf := range r.Templates {
			if tJS, ok := app.CompiledPaths[tf]; ok {
				b.WriteString(fmt.Sprintf("import Template%d from %q;\n", ti, filepath.ToSlash(tJS)))
			}
		}
		for li, lf := range r.Layouts {
			if lJS, ok := app.CompiledPaths[lf]; ok {
				b.WriteString(fmt.Sprintf("import Layout%d from %q;\n", li, filepath.ToSlash(lJS)))
			}
		}
		var slotNames []string
		for sName, sFile := range r.ParallelSlots {
			if sJS, ok := app.CompiledPaths[sFile]; ok {
				slotNames = append(slotNames, sName)
				b.WriteString(fmt.Sprintf("import Slot_%s from %q;\n", sName, filepath.ToSlash(sJS)))
			}
		}
		sort.Strings(slotNames)
		hasError := false
		if r.ErrorFile != "" {
			if eJS, ok := app.CompiledPaths[r.ErrorFile]; ok {
				hasError = true
				b.WriteString(fmt.Sprintf("import ErrorView from %q;\n", filepath.ToSlash(eJS)))
			}
		}
		if r.Loading != "" {
			if loadJS, ok := app.CompiledPaths[r.Loading]; ok {
				b.WriteString(fmt.Sprintf("import LoadingView from %q;\n", filepath.ToSlash(loadJS)))
				b.WriteString("export function loading(target) { return _mount(target, () => LoadingView({})); }\n")
			}
		}

		b.WriteString("\nexport function mount(target, ctx, $h) {\n")
		b.WriteString("  return _mount(target, () => {\n")
		if len(r.Layouts) == 0 {
			if hasError {
				b.WriteString("    try { return _call(Page, ctx, $h); } catch (err) { return _call(ErrorView, { error: err, reset: () => mount(target, ctx) }); }\n")
			} else {
				b.WriteString("    return _call(Page, ctx, $h);\n")
			}
		} else {
			pageExpr := "_call(Page, ctx)"
			if hasError {
				pageExpr = "(() => { try { return _call(Page, ctx); } catch (err) { return _call(ErrorView, { error: err, reset: () => mount(target, ctx) }); } })()"
			}
			for ti := len(r.Templates) - 1; ti >= 0; ti-- {
				if _, ok := app.CompiledPaths[r.Templates[ti]]; ok {
					pageExpr = fmt.Sprintf("_call(Template%d, { children: { $$nn: true, __nnRender() { return %s; } }, params: ctx.params })", ti, pageExpr)
				}
			}
			slotProps := ""
			if len(slotNames) > 0 {
				var sp []string
				for _, sn := range slotNames {
					sp = append(sp, fmt.Sprintf("%s: { $$nn: true, __nnRender() { return _call(Slot_%s, ctx); } }", sn, sn))
				}
				slotProps = ", " + strings.Join(sp, ", ")
			}
			renderExpr := pageExpr
			for li := len(r.Layouts) - 1; li >= 0; li-- {
				if _, ok := app.CompiledPaths[r.Layouts[li]]; ok {
					if li == 0 {
						renderExpr = fmt.Sprintf("_call(Layout%d, { children: { $$nn: true, __nnRender() { return %s; } }, params: ctx.params%s }, $h)", li, renderExpr, slotProps)
					} else {
						renderExpr = fmt.Sprintf("_call(Layout%d, { children: { $$nn: true, __nnRender() { return %s; } }, params: ctx.params%s })", li, renderExpr, slotProps)
					}
				}
			}
			b.WriteString(fmt.Sprintf("    return %s;\n", renderExpr))
		}
		b.WriteString("  });\n}\n")

		if err := os.WriteFile(wrapperPath, []byte(b.String()), 0o644); err != nil {
			return "", err
		}

		titlePart := ""
		if r.Title != "" {
			titlePart = fmt.Sprintf(", title: %q", r.Title)
		}
		if r.IsIntercept {
			routeEntries = append(routeEntries, fmt.Sprintf(
				`  { path: %q, pattern: %q, paramNames: %s, intercept: true%s, load: () => import(%q) }`,
				r.URLPath, r.Regex, paramsJSON, titlePart, filepath.ToSlash(wrapperPath),
			))
		} else {
			routeEntries = append(routeEntries, fmt.Sprintf(
				`  { path: %q, pattern: %q, paramNames: %s%s, load: () => import(%q) }`,
				r.URLPath, r.Regex, paramsJSON, titlePart, filepath.ToSlash(wrapperPath),
			))
		}
	}

	// Extract actual CSS specifiers imported by RootLayout via official TypeScript/tsc AST.
	rootImportedCSS := map[string]bool{}
	if rootLayoutSrc != "" {
		rootSF := tsshim.ParseFile("layout.tsx", rootLayoutSrc)
		for _, imp := range tsshim.ExtractImports(rootSF) {
			if strings.HasSuffix(strings.ToLower(imp.Specifier), ".css") {
				rootImportedCSS[filepath.Base(imp.Specifier)] = true
			}
		}
	}

	var entry strings.Builder
	entry.WriteString(`import { createRouter } from "@native-next/next";` + "\n")
	if len(g.LocalFonts) > 0 {
		entry.WriteString(`import "@native-next/fonts.css";` + "\n")
	}
	if islandsPath != "" {
		entry.WriteString(fmt.Sprintf("import { islands as _islands } from %q;\n", filepath.ToSlash(islandsPath)))
	}
	for _, css := range m.GlobalCSS {
		if strings.HasSuffix(strings.ToLower(css), ".module.css") {
			continue
		}
		if islandsPath == "" && rootImportedCSS[filepath.Base(css)] {
			continue
		}
		rel, err := filepath.Rel(m.AppDir, css)
		if err == nil {
			entry.WriteString(fmt.Sprintf("import %q;\n", filepath.ToSlash(filepath.Join(app.AppStage, rel))))
		}
	}
	entry.WriteString("\nconst routes = [\n")
	entry.WriteString(strings.Join(routeEntries, ",\n"))
	entry.WriteString("\n];\n")
	if islandsPath != "" {
		entry.WriteString("routes._islands = _islands;\n")
	}

	if m.NotFoundFile != "" {
		if nfJS, ok := app.CompiledPaths[m.NotFoundFile]; ok {
			nfWrapper := filepath.Join(wrappersDir, "notfound.js")
			nfCode := fmt.Sprintf(
				"import { mount as _mount } from \"@native-next/runtime\";\nimport NotFound from %q;\nexport function mount(target, ctx) { return _mount(target, () => NotFound(ctx)); }\n",
				filepath.ToSlash(nfJS),
			)
			if err := os.WriteFile(nfWrapper, []byte(nfCode), 0o644); err != nil {
				return "", err
			}
			entry.WriteString(fmt.Sprintf("routes._notFound = () => import(%q);\n", filepath.ToSlash(nfWrapper)))
		}
	}
	if m.ForbiddenFile != "" {
		if fbJS, ok := app.CompiledPaths[m.ForbiddenFile]; ok {
			fbWrapper := filepath.Join(wrappersDir, "forbidden.js")
			fbCode := fmt.Sprintf(
				"import { mount as _mount } from \"@native-next/runtime\";\nimport Forbidden from %q;\nexport function mount(target, ctx) { return _mount(target, () => Forbidden(ctx)); }\n",
				filepath.ToSlash(fbJS),
			)
			if err := os.WriteFile(fbWrapper, []byte(fbCode), 0o644); err != nil {
				return "", err
			}
			entry.WriteString(fmt.Sprintf("routes._forbidden = () => import(%q);\n", filepath.ToSlash(fbWrapper)))
		}
	}
	if m.UnauthorizedFile != "" {
		if unJS, ok := app.CompiledPaths[m.UnauthorizedFile]; ok {
			unWrapper := filepath.Join(wrappersDir, "unauthorized.js")
			unCode := fmt.Sprintf(
				"import { mount as _mount } from \"@native-next/runtime\";\nimport Unauthorized from %q;\nexport function mount(target, ctx) { return _mount(target, () => Unauthorized(ctx)); }\n",
				filepath.ToSlash(unJS),
			)
			if err := os.WriteFile(unWrapper, []byte(unCode), 0o644); err != nil {
				return "", err
			}
			entry.WriteString(fmt.Sprintf("routes._unauthorized = () => import(%q);\n", filepath.ToSlash(unWrapper)))
		}
	}

	if islandsPath != "" {
		entry.WriteString(fmt.Sprintf("\nimport { islands as _nnIslands } from %q;\nconst root = document.getElementById(\"__nn\");\ncreateRouter(routes, root, _nnIslands);\n", filepath.ToSlash(islandsPath)))
	} else {
		entry.WriteString("\nconst root = document.getElementById(\"__nn\");\ncreateRouter(routes, root);\n")
	}
	entryPath := filepath.Join(app.StageDir, "entry.js")
	if err := os.WriteFile(entryPath, []byte(entry.String()), 0o644); err != nil {
		return "", err
	}
	return entryPath, nil
}

// hasTailwindDirective uses the W3C CSS Level 3 lexer (`tdewolff/parse/v2/css`)
// to detect `@tailwind` or `@import "tailwindcss"` rules accurately (ignoring comments/strings).
func hasTailwindDirective(rawCSS string) bool {
	l := csslex.NewLexer(parse.NewInput(bytes.NewBufferString(rawCSS)))
	expectImportTarget := false
	for {
		tt, data := l.Next()
		if tt == csslex.ErrorToken {
			return false
		}
		if tt == csslex.WhitespaceToken || tt == csslex.CommentToken {
			continue
		}
		if tt == csslex.AtKeywordToken {
			kw := strings.ToLower(string(data))
			if kw == "@tailwind" {
				return true
			}
			expectImportTarget = (kw == "@import")
			continue
		}
		if expectImportTarget {
			if tt == csslex.StringToken {
				s := strings.Trim(string(data), `"'`)
				if s == "tailwindcss" || strings.HasPrefix(s, "tailwindcss/") {
					return true
				}
			}
			expectImportTarget = false
		}
	}
}

func maybeCompileTailwind(projectDir, srcPath, dstPath, rawCSS string) bool {
	if !hasTailwindDirective(rawCSS) {
		return false
	}
	var cmd *exec.Cmd
	if _, err := exec.LookPath("bunx"); err == nil {
		cmd = exec.Command("bunx", "@tailwindcss/cli", "-i", srcPath, "-o", dstPath, "--minify")
	} else if _, err := exec.LookPath("npx"); err == nil {
		cmd = exec.Command("npx", "--yes", "@tailwindcss/cli", "-i", srcPath, "-o", dstPath, "--minify")
	} else {
		return false
	}
	cmd.Dir = projectDir
	return cmd.Run() == nil
}

const nccAmbientDTS = `
declare module "*.css";
declare module "*.module.css" { const styles: Record<string, string>; export default styles; }
type PageProps<T extends string = string> = { params: Promise<Record<string, any>>; searchParams: Promise<Record<string, any>> };
type LayoutProps<T extends string = string> = { params: Promise<Record<string, any>>; children: any; [slot: string]: any };
declare const process: any;
declare const Buffer: any;
declare module "next" {
  export type Metadata = Record<string, any>;
  export type ResolvingMetadata = Promise<Record<string, any>>;
  export type NextConfig = Record<string, any>;
}
declare module "next/dist/*";
declare namespace React {
  export type ReactNode = any;
  export type ReactElement<P = any> = any;
  export type FC<P = {}> = (props: P) => any;
  export type CSSProperties = Record<string, any>;
  export type ChangeEvent<T = any> = { target: T; currentTarget: T; preventDefault(): void; stopPropagation(): void };
  export type FormEvent<T = any> = { target: T; currentTarget: T; preventDefault(): void; stopPropagation(): void };
  export type MouseEvent<T = any> = { target: T; currentTarget: T; preventDefault(): void; stopPropagation(): void };
  export type KeyboardEvent<T = any> = { key: string; target: T; currentTarget: T; preventDefault(): void; stopPropagation(): void };
  export type RefObject<T> = { current: T | null };
  export type Dispatch<A> = (value: A) => void;
  export type SetStateAction<S> = S | ((prevState: S) => S);
  export type ComponentProps<T = any> = Record<string, any>;
  export type PropsWithChildren<P = unknown> = P & { children?: any };
}
declare module "@native-next/runtime" {
  export const $T: Record<number, any>;
  export function $f(initVals?: any[]): any;
  export function $g(frame: any, idx: number): any;
  export function $s(frame: any, idx: number, next: any): void;
  export function $w(frame: any, fn: () => any): void;
  export function $e(frame: any, slots: number[], fn: () => any): void;
  export function $d(frame: any): void;
  export function $q(fn: () => void): void;
  export function $ql(fn: () => void): void;
  export function $qp(fn: () => void): void;
  export function $dispose(node: any): void;
  export function $cx(ctx: any, onChange: (v: any) => void): [any, (() => void) | null];
  export function $ses(subscribe: any, getSnapshot: any, onChange: () => void): [any, (() => void) | null];
  export function $trEnter(): void;
  export function $trExit(): void;
  export function $onTrEnd(fn: () => void): void;
  export function $defer(fn: (() => void) | null, prev?: any): any;
  export function $reconcile(parent: any, oldEntries: any[], nextEntries: any[], refNode: any, isMulti?: boolean): void;
  export const $formCtx: any;
  export function $formAct(el: any, fn: any, cell?: any): void;
  export function $formBtnAct(el: any, fn: any): void;
  export function requestFormReset(form: any): void;
  export function $depsChanged(prev: any, next: any): boolean;
  export function $id(): string;
  export function $ref(el: any, r: any, val?: any): void;
  export function $hoistHead(el: any): any;
  export function $cprop(el: any, key: string, val: any): void;
  export function $unmount(node: any): void;
  export function $actHidden(): boolean;
  export function $actEnterHidden(): void;
  export function $actExitHidden(): void;
  export function $suspendTree(node: any): void;
  export function $resumeTree(node: any): void;
  export function snapCtx(): any;
  export function runCtx<T = any>(snap: any, fn: () => T): T;
  export function $fl(): void;
  export function $flSync(): void;
  export function onCleanup(fn: () => void): void;
  export function untrack<T = any>(fn: () => T): T;
  export function signal<T = any>(init: T): [() => T, (v: T | ((prev: T) => T)) => void];
  export function effect(fn: () => any): void;
  export function memo<T = any>(fn: () => T): () => T;
  export function template(html: string, isSVG?: boolean): () => any;
  export function text(node: Text, fn: () => any): void;
  export function insert(anchor: Node, val: any, prev?: Node[], mode?: number): Node[];
  export function attr(el: Element, name: string, fn: any): void;
  export function prop(el: Element, name: string, fn: any): void;
  export function style(el: Element, fn: any): void;
  export function on(el: Element, event: string, handler: any): void;
  export function applyDocAttrs(htmlAttrs?: Record<string, any> | null, bodyAttrs?: Record<string, any> | null): void;
  export function spread(el: Element, getProps: () => Record<string, any>): void;
  export function when(anchor: Node, cond: () => any, thenFn: () => any, elseFn?: () => any): void;
  export function fragment(children: any[]): DocumentFragment;
  export function dynTag(tag: any, props?: Record<string, any>): any;
  export function toNodes(out: any): Node[];
  export function mount(target: Element, render: () => any): () => void;
  export function hydrateIslands(root: Element, islands: Record<string, () => Promise<any>>): Promise<() => void>;
}
declare module "@native-next/next" {
  export const Link: any;
  export const Image: any;
  export const Script: any;
  export const dynamic: any;
  export const localFont: any;
  export const googleFont: any;
  export const useRouter: any;
  export const usePathname: any;
  export const useSearchParams: any;
  export const useParams: any;
  export const __nnRouter: any;
  export function __nnSubPathname(cb: () => void): () => void;
  export function __nnGetPathname(): string;
  export function __nnSubSearch(cb: () => void): () => void;
  export function __nnGetSearchParams(): URLSearchParams;
  export function __nnSubParams(cb: () => void): () => void;
  export function __nnGetParams(): Record<string, any>;
  export const useSelectedLayoutSegment: any;
  export const useSelectedLayoutSegments: any;
  export const useServerInsertedHTML: any;
  export const redirect: any;
  export const permanentRedirect: any;
  export const notFound: any;
  export const forbidden: any;
  export const unauthorized: any;
  export const createRouter: any;
}
declare module "@native-next/server" {
  export const NextRequest: any;
  export const NextResponse: any;
  export const cookies: any;
  export const headers: any;
  export const connection: any;
  export const after: any;
  export const userAgent: any;
  export const cacheLife: any;
  export const cacheTag: any;
  export const updateTag: any;
  export const revalidatePath: any;
  export const revalidateTag: any;
  export const unstable_cache: any;
  export const __nnUseCache: any;
  export const redirect: any;
  export const permanentRedirect: any;
  export const notFound: any;
  export const forbidden: any;
  export const unauthorized: any;
}
declare module "@native-next/react-compat" {
  const React: any;
  export default React;
  export function $blk(html: string, walks: number[], ops: any[], isSVG?: boolean): ((v: any[]) => any) & { k: (k: any, v: any[]) => any };
  export type ReactNode = any;
  export type ReactElement<P = any> = any;
  export type FC<P = {}> = (props: P) => any;
  export type CSSProperties = Record<string, any>;
  export type ChangeEvent<T = any> = any;
  export type FormEvent<T = any> = any;
  export type MouseEvent<T = any> = any;
  export type KeyboardEvent<T = any> = any;
  export type RefObject<T> = { current: T | null };
  export type Dispatch<A> = (value: A) => void;
  export type SetStateAction<S> = S | ((prevState: S) => S);
  export type ComponentProps<T = any> = Record<string, any>;
  export type PropsWithChildren<P = unknown> = P & { children?: any };
  export const Fragment: any;
  export const Suspense: any;
  export const Activity: any;
  export const StrictMode: any;
  export const Profiler: any;
  export const Component: any;
  export const PureComponent: any;
  export const Children: any;
  export const createElement: any;
  export const cloneElement: any;
  export const isValidElement: any;
  export const createContext: any;
  export const createRef: any;
  export const forwardRef: any;
  export const memo: any;
  export const lazy: any;
  export const cache: any;
  export const cacheSignal: any;
  export const captureOwnerStack: any;
  export function c(size: number): any[];
  export const flushSync: any;
  export const unstable_batchedUpdates: any;
  export const startTransition: any;
  export const use: any;
  export const useState: any;
  export const useReducer: any;
  export const useRef: any;
  export const useMemo: any;
  export const useCallback: any;
  export const useEffect: any;
  export const useLayoutEffect: any;
  export const useInsertionEffect: any;
  export const useEffectEvent: any;
  export const useSyncExternalStore: any;
  export const useDeferredValue: any;
  export const useDebugValue: any;
  export const useImperativeHandle: any;
  export const useContext: any;
  export const useId: any;
  export const useTransition: any;
  export const useFormStatus: any;
  export const requestFormReset: any;
  export const prefetchDNS: any;
  export const preconnect: any;
  export const preload: any;
  export const preloadModule: any;
  export const preinit: any;
  export const preinitModule: any;
  export const useActionState: any;
  export const useOptimistic: any;
  export const createRoot: any;
  export const hydrateRoot: any;
  export const createPortal: any;
  export const version: string;
}
declare var global: any;
declare module "server-only" {}
declare module "next" {
  export type Metadata = any;
  export type ResolvingMetadata = any;
  export type Viewport = any;
  export type Route<T = string> = any;
  export default any;
}
`

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}
