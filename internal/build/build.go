package build

import (
	"fmt"
	"os"
	"time"

	"github.com/mayukh/native-next/internal/bundle"
	"github.com/mayukh/native-next/internal/transform/compiler"
	"github.com/mayukh/native-next/internal/construct"
	"github.com/mayukh/native-next/internal/progress"
	"github.com/mayukh/native-next/internal/understand/deps"
	nccerr "github.com/mayukh/native-next/internal/errors"
	"github.com/mayukh/native-next/internal/understand/router"
	"github.com/mayukh/native-next/internal/transform"
	"github.com/mayukh/native-next/internal/understand"
	"github.com/mayukh/native-next/internal/bundle/vercel"
	bundlemod "github.com/mayukh/native-next/modules/bundle"
	constructmod "github.com/mayukh/native-next/modules/construct"
	transformmod "github.com/mayukh/native-next/modules/transform"
	understandmod "github.com/mayukh/native-next/modules/understand"
	"github.com/mayukh/native-next/pkg/adapter"
)

// Compile executes the 4-module stateless adapter pipeline:
//
//	ProjectInput -> [modules/understand] -> UnderstandingOutput
//	             -> [modules/transform]  -> TransformOutput
//	             -> [modules/construct]  -> ConstructOutput
//	             -> [modules/bundle]     -> BundleOutput
func Compile(projectDir string) (stats *Stats, err error) {
	return CompileWithProgress(projectDir, nil)
}

// CompileOptions configures a `ncc compile` invocation.
type CompileOptions struct {
	ProjectDir string
	OutDir     string // optional custom output dir (default: <ProjectDir>/.vercel/output)
	Progress   *progress.Reporter
}

// CompileWithProgress executes the 4-module stateless adapter pipeline while
// streaming non-blocking updates to rep (may be nil).
func CompileWithProgress(projectDir string, rep *progress.Reporter) (stats *Stats, err error) {
	return CompileWithOptions(CompileOptions{
		ProjectDir: projectDir,
		Progress:   rep,
	})
}

// CompileWithOptions executes the 4-module stateless adapter pipeline with explicit options.
func CompileWithOptions(opts CompileOptions) (stats *Stats, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = nccerr.FromPanic(r)
		}
	}()

	start := time.Now()
	projectDir := opts.ProjectDir
	rep := opts.Progress
	var onProgress func(stage, label string, done bool)
	if rep != nil {
		onProgress = rep.Report
	}

	// Stage 1: Understanding adapter (stateless I/O)
	uAdapter := understandmod.New(func(in adapter.ProjectInput) (adapter.UnderstandingOutput, error) {
		return runUnderstand(in, onProgress)
	})
	uOut, err := uAdapter.Run(adapter.ProjectInput{ProjectDir: projectDir})
	if err != nil {
		return nil, err
	}

	// Stage 2: Transformer adapter (knows ONLY UnderstandingOutput)
	tAdapter := transformmod.New(func(in adapter.UnderstandingOutput) (adapter.TransformOutput, error) {
		return runTransform(in, onProgress)
	})
	tOut, err := tAdapter.Run(uOut)
	if err != nil {
		return nil, err
	}

	stats = &Stats{
		ProjectDir:   tOut.ProjectDir,
		Routes:       len(tOut.Routes),
		APIRoutes:    len(tOut.APIRoutes),
		Actions:      len(tOut.Actions),
		CSSModules:   len(tOut.CSS),
		CompiledFile: len(tOut.Modules),
		Templates:    tOut.Templates,
		Coalesced:    tOut.Coalesced,
		Signals:      tOut.Signals,
		PureDeps:     tOut.PureDeps,
		CompatDeps:   tOut.CompatDeps,
		Diagnostics:  fromDiagSpecs(tOut.Diagnostics),
	}
	for _, d := range stats.Diagnostics {
		if d.Severity == compiler.SeverityError {
			return stats, fmt.Errorf("compilation failed: %s", d.String())
		}
	}

	// Stage 3: Construction adapter (knows ONLY TransformOutput)
	cAdapter := constructmod.New(func(in adapter.TransformOutput) (adapter.ConstructOutput, error) {
		return runConstruct(in, opts.OutDir, onProgress)
	})
	cOut, err := cAdapter.Run(tOut)
	if err != nil {
		return stats, err
	}
	defer os.RemoveAll(cOut.StageDir)
	stats.OutputDir = cOut.OutDir
	stats.Diagnostics = fromDiagSpecs(cOut.Diagnostics)
	for _, d := range stats.Diagnostics {
		if d.Severity == compiler.SeverityError {
			return stats, fmt.Errorf("type verification failed: %s", d.String())
		}
	}

	// Stage 4: Bundling adapter (knows ONLY ConstructOutput)
	bAdapter := bundlemod.New(func(in adapter.ConstructOutput) (adapter.BundleOutput, error) {
		return runBundle(in, onProgress)
	})
	bOut, err := bAdapter.Run(cOut)
	if err != nil {
		return stats, err
	}

	stats.JSBytes = bOut.JSBytes
	stats.CSSBytes = bOut.CSSBytes
	stats.Duration = time.Since(start)
	return stats, nil
}

// Stats summarizes a completed `ncc compile` run across all 4 adapter modules.
type Stats struct {
	ProjectDir   string
	OutputDir    string
	Routes       int
	APIRoutes    int
	Actions      int
	CSSModules   int
	CompiledFile int
	Templates    int
	Coalesced    int
	Signals      int
	PureDeps     int
	CompatDeps   int
	JSBytes      int64
	CSSBytes     int64
	Diagnostics  []compiler.Diagnostic
	Duration     time.Duration
}

func runUnderstand(in adapter.ProjectInput, onProgress func(stage, label string, done bool)) (adapter.UnderstandingOutput, error) {
	g, err := understand.AnalyzeWithProgress(in.ProjectDir, onProgress)
	if err != nil {
		return adapter.UnderstandingOutput{}, err
	}
	out := adapter.UnderstandingOutput{
		ProjectDir:     g.ProjectDir,
		AppDir:         g.Manifest.AppDir,
		ScanRoot:       g.ScanRoot,
		PublicDir:      g.Manifest.PublicDir,
		RootLayout:       g.Manifest.RootLayout,
		NotFoundFile:     g.Manifest.NotFoundFile,
		ForbiddenFile:    g.Manifest.ForbiddenFile,
		UnauthorizedFile: g.Manifest.UnauthorizedFile,
		GlobalError:      g.Manifest.GlobalError,
		MiddlewareFile: g.Manifest.MiddlewareFile,
		GlobalCSS:      g.Manifest.GlobalCSS,
		MetadataFiles:  g.Manifest.MetadataFiles,
		CSSFiles:         g.CSSFiles,
		CSSModules:       g.CSSModules,
		LocalFonts:       toLocalFontSpecs(g.LocalFonts),
		NextConfig:       toNextConfigSpec(g.NextConfig),
		ClientBoundaries:    g.ClientBoundaries,
		ServerClientEntries: g.ServerClientEntries,
		ServerClientExports: g.ServerClientExports,
		ClientExports:       toClientExportSpecs(g.ClientExports),
		ServerRoutes:     g.ServerRoutes,
		PureDeps:         g.Deps.PureCount,
		CompatDeps:       g.Deps.CompatCount,
	}
	for _, r := range g.Manifest.Routes {
		title := r.Title
		if title == "" {
			if pm := g.Modules[r.PageFile]; pm != nil && pm.Title != "" {
				title = pm.Title
			}
		}
		out.Routes = append(out.Routes, adapter.RouteSpec{
			URLPath: r.URLPath, Regex: r.Regex, ParamNames: r.ParamNames,
			PageFile: r.PageFile, Layouts: r.Layouts, Templates: r.Templates,
			Loading: r.Loading, ErrorFile: r.ErrorFile, ParallelSlots: r.ParallelSlots, Title: title, IsDynamic: r.IsDynamic, IsIntercept: r.IsIntercept,
		})
	}
	for _, a := range g.Manifest.APIRoutes {
		out.APIRoutes = append(out.APIRoutes, adapter.APIRouteSpec{URLPath: a.URLPath, Regex: a.Regex, File: a.File})
	}
	for _, m := range g.Modules {
		out.Modules = append(out.Modules, adapter.ModuleSpec{
			Path: m.Path, RelPath: m.RelPath, Raw: m.Raw, Directive: m.Directive, Title: m.Title, Desc: m.Desc,
		})
	}
	return out, nil
}

func runTransform(in adapter.UnderstandingOutput, onProgress func(stage, label string, done bool)) (adapter.TransformOutput, error) {
	g := rebuildGraphFromAdapter(in)
	tr, err := transform.RunWithProgress(g, onProgress)
	if err != nil {
		return adapter.TransformOutput{}, err
	}
	out := adapter.TransformOutput{
		ProjectDir: in.ProjectDir, AppDir: in.AppDir, ScanRoot: in.ScanRoot, PublicDir: in.PublicDir,
		NotFoundFile: in.NotFoundFile, ForbiddenFile: in.ForbiddenFile, UnauthorizedFile: in.UnauthorizedFile, MiddlewareFile: in.MiddlewareFile, GlobalCSS: in.GlobalCSS,
		MetadataFiles: in.MetadataFiles, CSSFiles: in.CSSFiles, LocalFonts: in.LocalFonts, Routes: in.Routes, APIRoutes: in.APIRoutes,
		NextConfig: in.NextConfig, ClientBoundaries: in.ClientBoundaries, ServerClientEntries: in.ServerClientEntries, ServerClientExports: in.ServerClientExports, ClientExports: in.ClientExports, ServerRoutes: in.ServerRoutes,
		PureDeps: in.PureDeps, CompatDeps: in.CompatDeps,
		RootTitle: tr.RootTitle, RootDesc: tr.RootDesc, RootLayout: tr.RootLayout,
		Templates: tr.Templates, Coalesced: tr.Coalesced, Signals: tr.Signals,
	}
	for _, m := range tr.Modules {
		out.Modules = append(out.Modules, adapter.TransformedModuleSpec{OrigPath: m.OrigPath, RelJS: m.RelJS, Code: m.Code})
	}
	for _, c := range tr.CSS {
		out.CSS = append(out.CSS, adapter.TransformedCSSSpec{OrigPath: c.OrigPath, RelPath: c.RelPath, ScopedCSS: c.ScopedCSS, JSModule: c.JSModule})
	}
	for _, h := range tr.StaticHTML {
		out.StaticHTML = append(out.StaticHTML, adapter.StaticHTMLSpec{RelFile: h.RelFile, RoutePath: h.RoutePath, BodyHTML: h.BodyHTML})
	}
	for _, a := range tr.Actions {
		out.Actions = append(out.Actions, adapter.ServerActionSpec{ID: a.ID, Name: a.Name, SourceFile: a.SourceFile})
	}
	for _, d := range tr.Diagnostics {
		out.Diagnostics = append(out.Diagnostics, adapter.DiagnosticSpec{Code: d.Code, Severity: string(d.Severity), File: d.File, Line: d.Line, Message: d.Message})
	}
	return out, nil
}

func runConstruct(in adapter.TransformOutput, outDir string, onProgress func(stage, label string, done bool)) (adapter.ConstructOutput, error) {
	g := &understand.ProjectGraph{
		ProjectDir: in.ProjectDir, ScanRoot: in.ScanRoot,
		Manifest:         toManifest(in.ProjectDir, in.AppDir, in.PublicDir, in.NotFoundFile, in.MiddlewareFile, in.GlobalCSS, in.MetadataFiles, in.Routes, in.APIRoutes),
		CSSFiles:         in.CSSFiles,
		LocalFonts:       fromLocalFontSpecs(in.LocalFonts),
		ClientBoundaries:    in.ClientBoundaries,
		ServerClientEntries: in.ServerClientEntries,
		ServerClientExports: in.ServerClientExports,
		ClientExports:       fromClientExportSpecs(in.ClientExports),
		ServerRoutes:     in.ServerRoutes,
	}
	g.Manifest.ForbiddenFile = in.ForbiddenFile
	g.Manifest.UnauthorizedFile = in.UnauthorizedFile
	tr := &transform.Result{RootTitle: in.RootTitle, RootDesc: in.RootDesc, RootLayout: in.RootLayout}
	for _, m := range in.Modules {
		tr.Modules = append(tr.Modules, transform.OutputModule{OrigPath: m.OrigPath, RelJS: m.RelJS, Code: m.Code})
	}
	for _, c := range in.CSS {
		tr.CSS = append(tr.CSS, transform.OutputCSS{OrigPath: c.OrigPath, RelPath: c.RelPath, ScopedCSS: c.ScopedCSS, JSModule: c.JSModule})
	}
	app, err := construct.AssembleToWithProgress(g, tr, outDir, onProgress)
	if err != nil {
		return adapter.ConstructOutput{}, err
	}
	diags := append([]adapter.DiagnosticSpec(nil), in.Diagnostics...)
	for _, td := range app.TypeDiagnostics {
		sev := "warning"
		switch td.Code {
		case 2304, 2349, 2451:
			sev = "error"
		}
		diags = append(diags, adapter.DiagnosticSpec{
			Code:     fmt.Sprintf("TS%d", td.Code),
			Severity: sev,
			File:     td.File,
			Line:     td.Line,
			Message:  td.Message,
		})
	}
	var rscSpecs []adapter.RSCRouteSpec
	for _, rr := range app.RSCRoutes {
		rscSpecs = append(rscSpecs, adapter.RSCRouteSpec{
			ID: rr.ID, URLPath: rr.URLPath, Regex: rr.Regex, ParamNames: rr.ParamNames,
			PageFile: rr.PageFile, Layouts: rr.Layouts, ParallelSlots: rr.ParallelSlots, Title: rr.Title,
		})
	}
	return adapter.ConstructOutput{
		ProjectDir: in.ProjectDir, ScanRoot: in.ScanRoot, OutDir: app.OutDir, StaticDir: app.StaticDir,
		NNDir: app.NNDir, StageDir: app.StageDir, StageRoot: app.StageRoot, EntryPath: app.EntryPath,
		RuntimePath: app.RuntimePath, ShimsPath: app.ShimsPath, ReactCompat: app.ReactCompat,
		JSXRuntimePath: app.JSXRuntimePath, NextServerPath: app.NextServerPath, RSCServerPath: app.RSCServerPath,
		ClientBoundaries: in.ClientBoundaries, ClientExports: in.ClientExports, ServerRoutes: in.ServerRoutes,
		LocalFonts: in.LocalFonts,
		IslandIDs: app.IslandIDs, RSCRoutes: rscSpecs, RouteSpecs: in.Routes,
		MiddlewareFile: in.MiddlewareFile, MetadataFiles: in.MetadataFiles, APIRoutes: in.APIRoutes,
		Actions: in.Actions, StaticHTML: in.StaticHTML, NextConfig: in.NextConfig,
		RootTitle: in.RootTitle, RootDesc: in.RootDesc,
		Routes: len(in.Routes), CSSModules: len(in.CSS), CompiledFile: len(in.Modules),
		Templates: in.Templates, Coalesced: in.Coalesced, Signals: in.Signals,
		PureDeps: in.PureDeps, CompatDeps: in.CompatDeps, Diagnostics: diags,
	}, nil
}

func runBundle(in adapter.ConstructOutput, onProgress func(stage, label string, done bool)) (adapter.BundleOutput, error) {
	g := &understand.ProjectGraph{
		ProjectDir:       in.ProjectDir,
		ScanRoot:         in.ScanRoot,
		Manifest:         toManifest(in.ProjectDir, "", "", "", in.MiddlewareFile, nil, in.MetadataFiles, in.RouteSpecs, in.APIRoutes),
		NextConfig:       fromNextConfigSpec(in.NextConfig),
		ClientBoundaries:    in.ClientBoundaries,
		ServerClientEntries: in.ServerClientEntries,
		ServerClientExports: in.ServerClientExports,
		ClientExports:       fromClientExportSpecs(in.ClientExports),
		ServerRoutes:     in.ServerRoutes,
		LocalFonts:       fromLocalFontSpecs(in.LocalFonts),
	}
	tr := &transform.Result{RootTitle: in.RootTitle, RootDesc: in.RootDesc}
	for _, a := range in.Actions {
		tr.Actions = append(tr.Actions, compiler.ServerAction{ID: a.ID, Name: a.Name, SourceFile: a.SourceFile})
	}
	for _, h := range in.StaticHTML {
		tr.StaticHTML = append(tr.StaticHTML, transform.OutputHTML{RelFile: h.RelFile, RoutePath: h.RoutePath, BodyHTML: h.BodyHTML})
	}
	var rscRoutes []construct.RSCRouteSpec
	for _, rr := range in.RSCRoutes {
		rscRoutes = append(rscRoutes, construct.RSCRouteSpec{
			ID: rr.ID, URLPath: rr.URLPath, Regex: rr.Regex, ParamNames: rr.ParamNames,
			PageFile: rr.PageFile, Layouts: rr.Layouts, ParallelSlots: rr.ParallelSlots, Title: rr.Title,
		})
	}
	app := &construct.App{
		StageDir: in.StageDir, StageRoot: in.StageRoot, OutDir: in.OutDir, StaticDir: in.StaticDir,
		NNDir: in.NNDir, EntryPath: in.EntryPath, RuntimePath: in.RuntimePath, ShimsPath: in.ShimsPath,
		ReactCompat: in.ReactCompat, JSXRuntimePath: in.JSXRuntimePath, NextServerPath: in.NextServerPath,
		RSCServerPath: in.RSCServerPath, IslandIDs: in.IslandIDs, RSCRoutes: rscRoutes,
	}
	out, err := bundle.EmitWithProgress(g, tr, app, onProgress)
	if err != nil {
		return adapter.BundleOutput{}, err
	}
	return adapter.BundleOutput{
		ProjectDir: in.ProjectDir, OutputDir: in.OutDir, Routes: in.Routes, APIRoutes: len(in.APIRoutes),
		Actions: len(in.Actions), CSSModules: in.CSSModules, CompiledFile: in.CompiledFile,
		Templates: in.Templates, Coalesced: in.Coalesced, Signals: in.Signals,
		PureDeps: in.PureDeps, CompatDeps: in.CompatDeps,
		JSBytes: out.JSBytes, CSSBytes: out.CSSBytes, Diagnostics: in.Diagnostics,
	}, nil
}

func rebuildGraphFromAdapter(in adapter.UnderstandingOutput) *understand.ProjectGraph {
	g := &understand.ProjectGraph{
		ProjectDir: in.ProjectDir, ScanRoot: in.ScanRoot,
		Manifest:   toManifest(in.ProjectDir, in.AppDir, in.PublicDir, in.NotFoundFile, in.MiddlewareFile, in.GlobalCSS, in.MetadataFiles, in.Routes, in.APIRoutes),
		Deps:       &deps.Report{PureCount: in.PureDeps, CompatCount: in.CompatDeps},
		NextConfig: fromNextConfigSpec(in.NextConfig),
		Modules:    map[string]*understand.ParsedModule{},
		RawSources: map[string]string{},
		CSSFiles:   in.CSSFiles,
		CSSModules: in.CSSModules,
	}
	g.Manifest.RootLayout = in.RootLayout
	g.Manifest.GlobalError = in.GlobalError
	for _, m := range in.Modules {
		g.RawSources[m.Path] = m.Raw
		g.Modules[m.Path] = &understand.ParsedModule{
			Path: m.Path, RelPath: m.RelPath, Raw: m.Raw, Directive: m.Directive, Title: m.Title, Desc: m.Desc,
		}
	}
	return g
}

func toManifest(projectDir, appDir, publicDir, notFound, middleware string, globalCSS, metaFiles []string, routes []adapter.RouteSpec, apiRoutes []adapter.APIRouteSpec) *router.Manifest {
	m := &router.Manifest{
		ProjectDir: projectDir, AppDir: appDir, PublicDir: publicDir, NotFoundFile: notFound,
		MiddlewareFile: middleware, GlobalCSS: globalCSS, MetadataFiles: metaFiles,
	}
	for _, r := range routes {
		m.Routes = append(m.Routes, router.Route{
			URLPath: r.URLPath, Regex: r.Regex, ParamNames: r.ParamNames, PageFile: r.PageFile,
			Layouts: r.Layouts, Templates: r.Templates, Loading: r.Loading, ErrorFile: r.ErrorFile,
			ParallelSlots: r.ParallelSlots, Title: r.Title, IsDynamic: r.IsDynamic, IsIntercept: r.IsIntercept,
		})
	}
	for _, a := range apiRoutes {
		m.APIRoutes = append(m.APIRoutes, router.APIRoute{URLPath: a.URLPath, Regex: a.Regex, File: a.File})
	}
	return m
}

func toNextConfigSpec(cfg *vercel.NextConfigRules) adapter.NextConfigSpec {
	if cfg == nil {
		return adapter.NextConfigSpec{}
	}
	out := adapter.NextConfigSpec{BasePath: cfg.BasePath, TrailingSlash: cfg.TrailingSlash, Images: cfg.Images, ResolveAliases: cfg.ResolveAliases}
	for _, r := range cfg.Redirects {
		out.Redirects = append(out.Redirects, adapter.RouteRuleSpec{Src: r.Src, Dest: r.Dest, Headers: r.Headers, Handle: r.Handle, Status: r.Status})
	}
	for _, r := range cfg.Rewrites {
		out.Rewrites = append(out.Rewrites, adapter.RouteRuleSpec{Src: r.Src, Dest: r.Dest, Headers: r.Headers, Handle: r.Handle, Status: r.Status})
	}
	for _, r := range cfg.Headers {
		out.Headers = append(out.Headers, adapter.RouteRuleSpec{Src: r.Src, Dest: r.Dest, Headers: r.Headers, Handle: r.Handle, Status: r.Status})
	}
	return out
}

func fromNextConfigSpec(cfg adapter.NextConfigSpec) *vercel.NextConfigRules {
	out := &vercel.NextConfigRules{BasePath: cfg.BasePath, TrailingSlash: cfg.TrailingSlash, Images: cfg.Images, ResolveAliases: cfg.ResolveAliases}
	for _, r := range cfg.Redirects {
		out.Redirects = append(out.Redirects, vercel.RouteRule{Src: r.Src, Dest: r.Dest, Headers: r.Headers, Handle: r.Handle, Status: r.Status})
	}
	for _, r := range cfg.Rewrites {
		out.Rewrites = append(out.Rewrites, vercel.RouteRule{Src: r.Src, Dest: r.Dest, Headers: r.Headers, Handle: r.Handle, Status: r.Status})
	}
	for _, r := range cfg.Headers {
		out.Headers = append(out.Headers, vercel.RouteRule{Src: r.Src, Dest: r.Dest, Headers: r.Headers, Handle: r.Handle, Status: r.Status})
	}
	return out
}

func fromDiagSpecs(in []adapter.DiagnosticSpec) []compiler.Diagnostic {
	out := make([]compiler.Diagnostic, len(in))
	for i, d := range in {
		out[i] = compiler.Diagnostic{Code: d.Code, Severity: compiler.Severity(d.Severity), File: d.File, Line: d.Line, Message: d.Message}
	}
	return out
}

func toClientExportSpecs(in map[string]understand.ClientExportInfo) map[string]adapter.ClientExportSpec {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]adapter.ClientExportSpec, len(in))
	for k, v := range in {
		out[k] = adapter.ClientExportSpec{HasDefault: v.HasDefault, Named: v.Named}
	}
	return out
}

func fromClientExportSpecs(in map[string]adapter.ClientExportSpec) map[string]understand.ClientExportInfo {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]understand.ClientExportInfo, len(in))
	for k, v := range in {
		out[k] = understand.ClientExportInfo{HasDefault: v.HasDefault, Named: v.Named}
	}
	return out
}

func toLocalFontSpecs(in []understand.LocalFontSpec) []adapter.LocalFontSpec {
	if len(in) == 0 {
		return nil
	}
	out := make([]adapter.LocalFontSpec, len(in))
	for i, f := range in {
		srcs := make([]adapter.LocalFontSrcSpec, len(f.Src))
		for j, s := range f.Src {
			srcs[j] = adapter.LocalFontSrcSpec{AbsPath: s.AbsPath, Weight: s.Weight, Style: s.Style}
		}
		out[i] = adapter.LocalFontSpec{
			SourceFile:         f.SourceFile,
			Src:                srcs,
			Variable:           f.Variable,
			Display:            f.Display,
			Preload:            f.Preload,
			Fallback:           f.Fallback,
			AdjustFontFallback: f.AdjustFontFallback,
		}
	}
	return out
}

func fromLocalFontSpecs(in []adapter.LocalFontSpec) []understand.LocalFontSpec {
	if len(in) == 0 {
		return nil
	}
	out := make([]understand.LocalFontSpec, len(in))
	for i, f := range in {
		srcs := make([]understand.LocalFontSrc, len(f.Src))
		for j, s := range f.Src {
			srcs[j] = understand.LocalFontSrc{AbsPath: s.AbsPath, Weight: s.Weight, Style: s.Style}
		}
		out[i] = understand.LocalFontSpec{
			SourceFile:         f.SourceFile,
			Src:                srcs,
			Variable:           f.Variable,
			Display:            f.Display,
			Preload:            f.Preload,
			Fallback:           f.Fallback,
			AdjustFontFallback: f.AdjustFontFallback,
		}
	}
	return out
}
