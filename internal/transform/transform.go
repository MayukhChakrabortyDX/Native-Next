package transform

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/mayukh/native-next/internal/transform/compiler"
	nccerr "github.com/mayukh/native-next/internal/errors"
	"github.com/mayukh/native-next/internal/understand"
	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
)

// OutputModule represents a transformed JS module ready for Layer 3 (Construction).
type OutputModule struct {
	OrigPath string
	RelJS    string
	Code     string
}

// OutputCSS represents a processed CSS file (either global CSS or scoped CSS Module).
type OutputCSS struct {
	OrigPath  string
	RelPath   string
	ScopedCSS string
	JSModule  string // non-empty only for *.module.css
}

// OutputHTML represents a pre-rendered SSG HTML page with hydration markers.
type OutputHTML struct {
	RelFile   string
	RoutePath string
	BodyHTML  string
}

// Result is the complete output of Layer 2 (Transformer).
type Result struct {
	Modules     []OutputModule
	CSS         []OutputCSS
	StaticHTML  []OutputHTML
	Actions     []compiler.ServerAction
	Templates   int
	Coalesced   int
	Signals     int
	Diagnostics []compiler.Diagnostic
	RootTitle   string
	RootDesc    string
	RootLayout  string
}

// Run converts Layer 1's ProjectGraph into zero-runtime native JS, scoped CSS,
// Server Action RPC stubs, and pre-rendered HTML with hydration markers.
func Run(g *understand.ProjectGraph) (res *Result, err error) {
	return RunWithProgress(g, nil)
}

// RunWithProgress transforms Layer 1's ProjectGraph while emitting non-blocking progress callbacks.
func RunWithProgress(g *understand.ProjectGraph, onProgress func(stage, label string, done bool)) (res *Result, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = nccerr.FromPanic(r)
		}
	}()

	res = &Result{}

	// 1. Cross-file static component coalescing ("Qualance") & Tier 1.5 stateless wrapper inlining
	candidates := compiler.AnalyzeStaticComponents(g.RawSources)
	wrappers := compiler.AnalyzeStatelessWrappers(g.RawSources, g.ProjectDir)
	knownFiles := make(map[string]bool, len(g.RawSources))
	for p := range g.RawSources {
		knownFiles[filepath.Clean(p)] = true
	}

	// 2. Transform every parsed module in parallel (5-worker pool matching MaxSlots)
	// Deterministic order by sorting module paths before dispatch and merging by index.
	modPaths := make([]string, 0, len(g.Modules))
	for path := range g.Modules {
		modPaths = append(modPaths, path)
	}
	sort.Strings(modPaths)

	type modResult struct {
		module    OutputModule
		actions   []compiler.ServerAction
		coalesced int
		templates int
		signals   int
		diags     []compiler.Diagnostic
		isRoot    bool
		rootTitle string
		rootDesc  string
		rootRaw   string
		panicErr  error
	}
	modResults := make([]modResult, len(modPaths))
	jobs := make(chan int, len(modPaths))
	for i := range modPaths {
		jobs <- i
	}
	close(jobs)

	workers := 5
	if len(modPaths) < workers {
		workers = len(modPaths)
	}
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				func(i int) {
					path := modPaths[i]
					mod := g.Modules[path]
					label := filepath.ToSlash(mod.RelPath)
					if onProgress != nil {
						onProgress("transform", label, false)
						defer onProgress("transform", label, true)
					}
					defer func() {
						if r := recover(); r != nil {
							modResults[i].panicErr = nccerr.FromPanic(r)
						}
					}()

					ext := strings.ToLower(filepath.Ext(path))
					relTS := strings.TrimSuffix(mod.RelPath, ext) + ".ts"

					sum := sha256.Sum256([]byte(mod.RelPath))
					idPrefix := "act_" + hex.EncodeToString(sum[:3])
					if acts, stub, ok := compiler.ExtractServerActions(idPrefix, path, mod.Raw); ok {
						modResults[i] = modResult{
							actions: acts,
							module: OutputModule{
								OrigPath: path,
								RelJS:    relTS,
								Code:     stub,
							},
						}
						return
					}

					var inlineActs []compiler.ServerAction
					rawSrc := mod.Raw
					if iActs, iRewritten, iOK := compiler.ExtractInlineServerActions(idPrefix, path, rawSrc); iOK {
						inlineActs = iActs
						rawSrc = iRewritten
					}

					coalescedSrc, nCoalesced := compiler.CoalesceJSX(path, rawSrc, candidates)
					inlinedSrc, nInlined := compiler.InlineStatelessWrappers(path, coalescedSrc, wrappers, g.ProjectDir, knownFiles)
					compiled := compiler.CompileFile(path, inlinedSrc)
					mr := modResult{
						actions:   inlineActs,
						coalesced: nCoalesced + nInlined,
						templates: compiled.Templates,
						signals:   compiled.Signals,
						diags:     compiled.Diagnostics,
						module: OutputModule{
							OrigPath: path,
							RelJS:    relTS,
							Code:     compiled.Code,
						},
					}
					if path == g.Manifest.RootLayout {
						mr.isRoot = true
						mr.rootTitle = mod.Title
						mr.rootDesc = mod.Desc
						mr.rootRaw = mod.Raw
					}
					modResults[i] = mr
				}(idx)
			}
		}()
	}
	wg.Wait()

	for _, mr := range modResults {
		if mr.panicErr != nil {
			return nil, mr.panicErr
		}
		res.Actions = append(res.Actions, mr.actions...)
		res.Coalesced += mr.coalesced
		res.Templates += mr.templates
		res.Signals += mr.signals
		res.Diagnostics = append(res.Diagnostics, mr.diags...)
		if mr.isRoot {
			res.RootTitle = mr.rootTitle
			res.RootDesc = mr.rootDesc
			res.RootLayout = mr.rootRaw
		}
		res.Modules = append(res.Modules, mr.module)
	}

	// 3. Transform CSS Modules (*.module.css) with W3C CSS Level 3 lexer
	for _, cssPath := range g.CSSModules {
		rel, _ := filepath.Rel(g.ScanRoot, cssPath)
		label := filepath.ToSlash(rel)
		if onProgress != nil {
			onProgress("transform", label, false)
		}
		scoped, jsMod := transformCSSModule(rel, cssPath)
		res.CSS = append(res.CSS, OutputCSS{
			OrigPath:  cssPath,
			RelPath:   rel,
			ScopedCSS: scoped,
			JSModule:  jsMod,
		})
		if onProgress != nil {
			onProgress("transform", label, true)
		}
	}

	// 4. Pre-render static routes wrapped inside RootLayout HTML with numeric jump-table markers
	for _, r := range g.Manifest.Routes {
		if r.IsDynamic {
			continue
		}
		mod, ok := g.Modules[r.PageFile]
		if !ok {
			continue
		}
		bodyHTML := compiler.RenderStaticRoute(r.PageFile, mod.Raw, nil)
		if res.RootLayout != "" && bodyHTML != "" {
			bodyHTML = compiler.WrapLayoutHTML(res.RootLayout, bodyHTML)
		}
		relFile := "index.html"
		if r.URLPath != "/" {
			relFile = filepath.Join(strings.TrimPrefix(r.URLPath, "/"), "index.html")
		}
		res.StaticHTML = append(res.StaticHTML, OutputHTML{
			RelFile:   relFile,
			RoutePath: r.URLPath,
			BodyHTML:  bodyHTML,
		})
	}

	return res, nil
}

// transformCSSModule uses the W3C CSS Syntax Level 3 lexer (`tdewolff/parse/v2/css`)
// so ONLY selector class tokens (`.` + ident outside declaration blocks) are scoped.
// URLs (`url(./logo.png)`), `@import` paths, strings, and comments are never mangled.
func transformCSSModule(relPath, absPath string) (scopedCSS string, jsModule string) {
	sum := sha256.Sum256([]byte(relPath))
	hash := hex.EncodeToString(sum[:3])

	rawBytes, err := readFileBytes(absPath)
	if err != nil {
		return "", "export default {};\n"
	}

	mapping := map[string]string{}
	lexer := css.NewLexer(parse.NewInput(bytes.NewReader(rawBytes)))
	var out bytes.Buffer
	depth := 0
	sawDot := false
	for {
		tt, text := lexer.Next()
		if tt == css.ErrorToken {
			if lexer.Err() != io.EOF {
				out.Write(rawBytes)
			}
			break
		}
		switch tt {
		case css.LeftBraceToken:
			depth++
			sawDot = false
			out.Write(text)
		case css.RightBraceToken:
			if depth > 0 {
				depth--
			}
			sawDot = false
			out.Write(text)
		case css.DelimToken:
			if depth == 0 && len(text) == 1 && text[0] == '.' {
				sawDot = true
			} else {
				sawDot = false
			}
			out.Write(text)
		case css.IdentToken:
			if sawDot && depth == 0 {
				name := string(text)
				scoped, ok := mapping[name]
				if !ok {
					scoped = fmt.Sprintf("%s_%s", name, hash)
					mapping[name] = scoped
				}
				out.WriteString(scoped)
				sawDot = false
				continue
			}
			sawDot = false
			out.Write(text)
		default:
			sawDot = false
			out.Write(text)
		}
	}

	var props []string
	for k, v := range mapping {
		props = append(props, fmt.Sprintf("%q: %q", k, v))
	}
	jsModule = fmt.Sprintf("export default { %s };\n", strings.Join(props, ", "))
	return out.String(), jsModule
}
