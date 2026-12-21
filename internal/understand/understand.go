package understand

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/mayukh/native-next/internal/understand/deps"
	nccerr "github.com/mayukh/native-next/internal/errors"
	"github.com/mayukh/native-next/internal/understand/router"
	"github.com/mayukh/native-next/internal/bundle/vercel"
	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// ParsedModule holds the raw source and official Microsoft TypeScript/tsc AST
// for a single source file. Layer 1 NEVER writes custom parsers.
type ParsedModule struct {
	Path      string
	RelPath   string
	Raw       string
	AST       *tsshim.SourceFile
	Directive string // "use client" | "use server" | ""
	Title     string
	Desc      string
}

// ClientExportInfo records the default and named value exports of a `"use client"` boundary module.
type ClientExportInfo struct {
	HasDefault bool
	Named      []string
}

// LocalFontSrc describes a resolved font asset file inside a `next/font/local` declaration.
type LocalFontSrc struct {
	AbsPath string
	Weight  string
	Style   string
}

// LocalFontSpec describes a `next/font/local` declaration extracted via the official TS AST.
type LocalFontSpec struct {
	SourceFile         string
	Src                []LocalFontSrc
	Variable           string
	Display            string
	Preload            bool
	Fallback           []string
	AdjustFontFallback string
}

// ProjectGraph is the complete output of Layer 1 (Understanding).
type ProjectGraph struct {
	ProjectDir string
	ScanRoot   string // `src/` when using `src/app/`, otherwise `app/`
	Manifest   *router.Manifest
	Deps       *deps.Report
	NextConfig *vercel.NextConfigRules
	Modules           map[string]*ParsedModule
	RawSources        map[string]string
	CSSFiles          []string
	CSSModules        []string
	LocalFonts        []LocalFontSpec
	ClientBoundaries    map[string]bool
	ServerClientEntries map[string]bool
	ServerClientExports map[string][]string
	ClientExports       map[string]ClientExportInfo
	ServerOnlyModules map[string]bool
	ServerRoutes      map[string]bool
	ServerGraph       map[string]bool
	ClientGraph       map[string]bool
}

// Analyze inspects projectDir using official parsers only:
//   - router.Scan for Next.js 16 App Router topology
//   - Microsoft TypeScript/tsc (`tsshim.ParseFile`) for TS/TSX/JS/JSX ASTs
//   - deps.Analyze for package.json / node_modules dependency tiers
//   - vercel.LoadNextConfig for next.config.* rules
func Analyze(projectDir string) (*ProjectGraph, error) {
	return AnalyzeWithProgress(projectDir, nil)
}

// AnalyzeWithProgress inspects projectDir while emitting non-blocking progress callbacks.
func AnalyzeWithProgress(projectDir string, onProgress func(stage, label string, done bool)) (*ProjectGraph, error) {
	manifest, err := router.Scan(projectDir)
	if err != nil {
		return nil, err // User project layout error (no app/ dir)
	}

	scanRoot := manifest.ProjectDir
	if filepath.Dir(manifest.AppDir) == filepath.Join(manifest.ProjectDir, "src") {
		scanRoot = filepath.Dir(manifest.AppDir)
	}

	g := &ProjectGraph{
		ProjectDir: manifest.ProjectDir,
		ScanRoot:   scanRoot,
		Manifest:   manifest,
		Deps:       deps.Analyze(manifest.ProjectDir),
		NextConfig: vercel.LoadNextConfig(manifest.ProjectDir),
		Modules:    map[string]*ParsedModule{},
		RawSources: map[string]string{},
	}

	var srcPaths []string
	err = filepath.WalkDir(scanRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nccerr.Wrap(nccerr.CodeUnderstand, "understand", path, walkErr)
		}
		if d.IsDir() {
			name := d.Name()
			if strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			switch name {
			case "node_modules", "public", "tests", "test", "__tests__", "e2e", "playwright", "dist", "build", "out", "coverage", "fast_build", "scripts":
				if path != scanRoot {
					return filepath.SkipDir
				}
			}
			// Skip any pre-built output directory containing `config.json` + `static/`
			if path != scanRoot {
				if _, err1 := os.Stat(filepath.Join(path, "config.json")); err1 == nil {
					if info2, err2 := os.Stat(filepath.Join(path, "static")); err2 == nil && info2.IsDir() {
						return filepath.SkipDir
					}
				}
			}
			return nil
		}
		lower := strings.ToLower(path)
		base := strings.ToLower(filepath.Base(path))
		ext := strings.ToLower(filepath.Ext(path))
		if strings.HasSuffix(lower, ".module.css") {
			g.CSSModules = append(g.CSSModules, path)
			return nil
		}
		if ext == ".css" {
			g.CSSFiles = append(g.CSSFiles, path)
			return nil
		}
		if (ext != ".tsx" && ext != ".ts" && ext != ".jsx" && ext != ".js") || isAPIFile(path) || isTestFile(path) || strings.HasSuffix(lower, ".d.ts") {
			return nil
		}
		// Skip root-level config / middleware / instrumentation files when scanning ProjectDir.
		if filepath.Dir(path) == manifest.ProjectDir {
			if strings.Contains(base, ".config.") || base == "middleware.ts" || base == "middleware.js" || base == "proxy.ts" || base == "proxy.js" || base == "instrumentation.ts" || base == "instrumentation.js" {
				return nil
			}
		}
		srcPaths = append(srcPaths, path)
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Parse source files in parallel with a bounded 5-worker pool so up to 5 spinners stay active.
	type parseResult struct {
		path string
		mod  *ParsedModule
		err  error
	}
	results := make([]parseResult, len(srcPaths))
	jobs := make(chan int, len(srcPaths))
	for i := range srcPaths {
		jobs <- i
	}
	close(jobs)

	workers := 5
	if len(srcPaths) < workers {
		workers = len(srcPaths)
	}
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				path := srcPaths[idx]
				rel, _ := filepath.Rel(scanRoot, path)
				label := filepath.ToSlash(rel)
				if onProgress != nil {
					onProgress("understand", label, false)
				}
				raw, readErr := os.ReadFile(path)
				if readErr != nil {
					results[idx] = parseResult{err: nccerr.Wrap(nccerr.CodeUnderstand, "understand", path, readErr)}
					if onProgress != nil {
						onProgress("understand", label, true)
					}
					continue
				}
				src := string(raw)
				sf := tsshim.ParseFile(path, src)
				title, desc := tsshim.Metadata(sf)
				results[idx] = parseResult{
					path: path,
					mod: &ParsedModule{
						Path:      path,
						RelPath:   rel,
						Raw:       src,
						AST:       sf,
						Directive: tsshim.Directive(sf),
						Title:     title,
						Desc:      desc,
					},
				}
				if onProgress != nil {
					onProgress("understand", label, true)
				}
			}
		}()
	}
	wg.Wait()

	for _, r := range results {
		if r.err != nil {
			return nil, r.err
		}
		g.RawSources[r.path] = r.mod.Raw
		g.Modules[r.path] = r.mod
		if r.mod.AST != nil {
			for _, fc := range tsshim.ExtractLocalFonts(r.mod.AST) {
				spec := LocalFontSpec{
					SourceFile:         r.path,
					Variable:           fc.Variable,
					Display:            fc.Display,
					Preload:            fc.Preload,
					Fallback:           fc.Fallback,
					AdjustFontFallback: fc.AdjustFontFallback,
				}
				baseDir := filepath.Dir(r.path)
				for _, s := range fc.Src {
					absPath := filepath.Clean(filepath.Join(baseDir, filepath.FromSlash(s.Path)))
					spec.Src = append(spec.Src, LocalFontSrc{
						AbsPath: absPath,
						Weight:  s.Weight,
						Style:   s.Style,
					})
				}
				g.LocalFonts = append(g.LocalFonts, spec)
			}
		}
	}
	// Collect global CSS files imported by any App Router layout via official AST
	// (e.g. `import '../styles/globals.css'` or `import '@/styles/globals.css'`).
	seenGlobalCSS := map[string]bool{}
	for _, c := range g.Manifest.GlobalCSS {
		seenGlobalCSS[filepath.Clean(c)] = true
	}
	seenCSSFile := map[string]bool{}
	for _, c := range g.CSSFiles {
		seenCSSFile[filepath.Clean(c)] = true
	}
	for modPath, mod := range g.Modules {
		if mod == nil || mod.AST == nil {
			continue
		}
		base := strings.ToLower(filepath.Base(modPath))
		if base != "layout.tsx" && base != "layout.ts" && base != "layout.jsx" && base != "layout.js" {
			continue
		}
		for _, imp := range tsshim.ExtractImports(mod.AST) {
			spec := imp.Specifier
			lowerSpec := strings.ToLower(spec)
			if !strings.HasSuffix(lowerSpec, ".css") || strings.HasSuffix(lowerSpec, ".module.css") {
				continue
			}
			var resolved string
			switch {
			case strings.HasPrefix(spec, "."):
				resolved = filepath.Clean(filepath.Join(filepath.Dir(modPath), filepath.FromSlash(spec)))
			case strings.HasPrefix(spec, "@/"):
				resolved = filepath.Clean(filepath.Join(g.ScanRoot, filepath.FromSlash(strings.TrimPrefix(spec, "@/"))))
			default:
				continue
			}
			if _, err := os.Stat(resolved); err != nil {
				continue
			}
			if !seenGlobalCSS[resolved] {
				seenGlobalCSS[resolved] = true
				g.Manifest.GlobalCSS = append(g.Manifest.GlobalCSS, resolved)
			}
			if !seenCSSFile[resolved] {
				seenCSSFile[resolved] = true
				g.CSSFiles = append(g.CSSFiles, resolved)
			}
		}
	}

	buildBoundaryGraph(g)
	return g, nil
}

func isAPIFile(path string) bool {
	base := filepath.Base(path)
	return base == "route.ts" || base == "route.js"
}

func isTestFile(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return strings.Contains(base, ".test.") || strings.Contains(base, ".spec.")
}
