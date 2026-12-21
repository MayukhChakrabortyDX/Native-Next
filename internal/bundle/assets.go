package bundle

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/evanw/esbuild/pkg/api"
	tsshim "github.com/microsoft/TypeScript/tsc/shim"
	"github.com/mayukh/native-next/internal/bundle/vercel"
	"github.com/mayukh/native-next/internal/understand"
)

// clientNextShimsPlugin routes `next/image`, `next/link`, `next/navigation`, `next/script`,
// `next/dynamic`, `next/font/local`, and `next/font/google` imports inside third-party
// `node_modules` packages (e.g. `@atomity/ui`, `geist`) to Native Next's `@native-next/next`
// shims instead of bundling `node_modules/next`. For `next/font/local`, it also extracts
// `@font-face` rules from the importing package via official `tsgo` AST so esbuild's native
// file loader hashes, copies, and serves package-bundled `.woff2` fonts automatically.
func clientNextShimsPlugin() api.Plugin {
	return api.Plugin{
		Name: "nn-client-next-shims",
		Setup: func(build api.PluginBuild) {
			var mu sync.RWMutex
			pkgFontCSS := map[string]struct {
				css        string
				resolveDir string
			}{}

			build.OnResolve(api.OnResolveOptions{Filter: `^next/(image|link|navigation|script|dynamic|font/local|font/google|compat/router|router|head|headers|server|cache|og)$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				if args.Path == "next/font/local" && args.Importer != "" {
					if raw, err := os.ReadFile(args.Importer); err == nil {
						sf := tsshim.ParseFile(args.Importer, string(raw))
						specs := extractLocalFontSpecsFromAST(args.Importer, sf)
						if len(specs) > 0 {
							dir := filepath.Dir(args.Importer)
							css := renderLocalFontsCSS(dir, specs)
							if css != "" {
								key := filepath.ToSlash(args.Importer)
								mu.Lock()
								pkgFontCSS[key] = struct {
									css        string
									resolveDir string
								}{css: css, resolveDir: dir}
								mu.Unlock()
								return api.OnResolveResult{
									Path:      "next/font/local::" + key,
									Namespace: "nn-client-next",
								}, nil
							}
						}
					}
				}
				return api.OnResolveResult{
					Path:      args.Path,
					Namespace: "nn-client-next",
				}, nil
			})
			build.OnResolve(api.OnResolveOptions{Filter: `^@native-next/pkg-font:`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				return api.OnResolveResult{
					Path:      strings.TrimPrefix(args.Path, "@native-next/pkg-font:"),
					Namespace: "nn-pkg-fonts",
				}, nil
			})
			build.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "nn-pkg-fonts"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				mu.RLock()
				entry := pkgFontCSS[args.Path]
				mu.RUnlock()
				contents := entry.css
				return api.OnLoadResult{
					Contents:   &contents,
					Loader:     api.LoaderCSS,
					ResolveDir: entry.resolveDir,
				}, nil
			})
			build.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "nn-client-next"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				var code string
				switch {
				case args.Path == "next/image":
					code = `export { Image as default, Image } from "@native-next/next";`
				case args.Path == "next/link":
					code = `export { Link as default, Link, useLinkStatus } from "@native-next/next";`
				case args.Path == "next/script":
					code = `export { Script as default, Script } from "@native-next/next";`
				case args.Path == "next/dynamic":
					code = `export { dynamic as default, dynamic } from "@native-next/next";`
				case args.Path == "next/navigation":
					code = `export * from "@native-next/next";`
				case args.Path == "next/font/local":
					code = `export { localFont as default, localFont } from "@native-next/next";`
				case strings.HasPrefix(args.Path, "next/font/local::"):
					key := strings.TrimPrefix(args.Path, "next/font/local::")
					code = fmt.Sprintf("import %q;\nexport { localFont as default, localFont } from \"@native-next/next\";", "@native-next/pkg-font:"+key)
				case args.Path == "next/font/google":
					code = `export { googleFont as default, googleFont } from "@native-next/next";`
				case args.Path == "next/compat/router":
					code = `export function useRouter() { return null; } export default { useRouter };`
				case args.Path == "next/router":
					code = `import { useRouter } from "@native-next/next"; export { useRouter }; const Router = { events: { on() {}, off() {}, emit() {} } }; export { Router }; export default Router;`
				case args.Path == "next/head":
					code = `export default function Head({ children }) { return null; }`
				case args.Path == "next/headers":
					code = `export async function headers() { return new Headers(); } export async function cookies() { return { get() {}, getAll() { return []; }, has() { return false; }, set() {}, delete() {} }; } export async function draftMode() { return { isEnabled: false, enable() {}, disable() {} }; }`
				case args.Path == "next/server":
					code = `export class NextRequest extends Request { constructor(input, init) { super(input, init); this.nextUrl = new URL(typeof input === "string" ? input : input?.url || "http://localhost/"); } } export class NextResponse extends Response { static next() { return new Response(null); } static redirect(u, s) { return Response.redirect(u, s); } static json(b, i) { return Response.json(b, i); } static rewrite(u) { return new Response(null); } } export function userAgent() { return {}; } export function after(fn) { if (typeof fn === "function") fn(); } export async function connection() {}`
				case args.Path == "next/cache":
					code = `export function revalidatePath() {} export function revalidateTag() {} export function unstable_cache(fn) { return fn; } export function unstable_noStore() {} export function cacheLife() {} export function cacheTag() {}`
				case args.Path == "next/og":
					code = `export class ImageResponse extends Response {}`
				}
				return api.OnLoadResult{
					Contents: &code,
					Loader:   api.LoaderJS,
				}, nil
			})
		},
	}
}

func extractLocalFontSpecsFromAST(importerPath string, sf *tsshim.SourceFile) []understand.LocalFontSpec {
	rawSpecs := tsshim.ExtractLocalFonts(sf)
	if len(rawSpecs) == 0 {
		return nil
	}
	dir := filepath.Dir(importerPath)
	out := make([]understand.LocalFontSpec, 0, len(rawSpecs))
	for _, lf := range rawSpecs {
		spec := understand.LocalFontSpec{
			Variable:           lf.Variable,
			Display:            lf.Display,
			Fallback:           lf.Fallback,
			AdjustFontFallback: lf.AdjustFontFallback,
		}
		for _, s := range lf.Src {
			abs := s.Path
			if !filepath.IsAbs(abs) {
				abs = filepath.Clean(filepath.Join(dir, filepath.FromSlash(s.Path)))
			}
			spec.Src = append(spec.Src, understand.LocalFontSrc{
				AbsPath: abs,
				Weight:  s.Weight,
				Style:   s.Style,
			})
		}
		if len(spec.Src) > 0 {
			out = append(out, spec)
		}
	}
	return out
}

func renderLocalFontsCSS(baseDir string, fonts []understand.LocalFontSpec) string {
	var css strings.Builder
	for _, f := range fonts {
		key := fontKey(f)
		family := "__nn_font_" + key
		display := f.Display
		if display == "" {
			display = "swap"
		}
		for _, s := range f.Src {
			if _, err := os.Stat(s.AbsPath); err != nil {
				continue
			}
			rel, err := filepath.Rel(baseDir, s.AbsPath)
			if err != nil {
				continue
			}
			relSlash := filepath.ToSlash(rel)
			if !strings.HasPrefix(relSlash, ".") {
				relSlash = "./" + relSlash
			}
			fmtName := fontFormat(s.AbsPath)
			css.WriteString("@font-face {\n")
			css.WriteString(fmt.Sprintf("  font-family: '%s';\n", family))
			if fmtName != "" {
				css.WriteString(fmt.Sprintf("  src: url(%q) format(%q);\n", relSlash, fmtName))
			} else {
				css.WriteString(fmt.Sprintf("  src: url(%q);\n", relSlash))
			}
			css.WriteString(fmt.Sprintf("  font-display: %s;\n", display))
			if s.Weight != "" {
				css.WriteString(fmt.Sprintf("  font-weight: %s;\n", s.Weight))
			}
			if s.Style != "" {
				css.WriteString(fmt.Sprintf("  font-style: %s;\n", s.Style))
			}
			css.WriteString("}\n")
		}
		fallback := "system-ui, sans-serif"
		if len(f.Fallback) > 0 {
			fallback = strings.Join(f.Fallback, ", ")
		} else if f.AdjustFontFallback != "" {
			fallback = fmt.Sprintf("'%s', serif", f.AdjustFontFallback)
		}
		css.WriteString(fmt.Sprintf(".__nn_cls_%s { font-family: '%s', %s; }\n", key, family, fallback))
		if f.Variable != "" {
			css.WriteString(fmt.Sprintf(".__nn_var_%s { %s: '%s', %s; }\n", key, f.Variable, family, fallback))
		}
	}
	return css.String()
}

// assetLoaders offloads all font and image asset copying, content-hashing,
// deduplication, and CSS/JS URL rewriting directly to esbuild's native file loader.
func assetLoaders() map[string]api.Loader {
	return map[string]api.Loader{
		".woff2": api.LoaderFile,
		".woff":  api.LoaderFile,
		".ttf":   api.LoaderFile,
		".otf":   api.LoaderFile,
		".eot":   api.LoaderFile,
		".png":   api.LoaderFile,
		".jpg":   api.LoaderFile,
		".jpeg":  api.LoaderFile,
		".gif":   api.LoaderFile,
		".webp":  api.LoaderFile,
		".avif":  api.LoaderFile,
		".ico":   api.LoaderFile,
		".svg":   api.LoaderFile,
	}
}

func fontKey(f understand.LocalFontSpec) string {
	raw := ""
	if f.Variable != "" {
		raw = strings.TrimPrefix(f.Variable, "--")
	} else if len(f.Src) > 0 {
		base := filepath.Base(f.Src[0].AbsPath)
		raw = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if raw == "" {
		return "local"
	}
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

func fontFormat(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".woff2":
		return "woff2"
	case ".woff":
		return "woff"
	case ".ttf":
		return "truetype"
	case ".otf":
		return "opentype"
	case ".eot":
		return "embedded-opentype"
	default:
		return ""
	}
}

func fontMIME(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	case ".ttf":
		return "font/ttf"
	case ".otf":
		return "font/otf"
	default:
		return ""
	}
}

// nextFontsPlugin generates a virtual CSS module (`@native-next/fonts.css`) containing
// `@font-face`, `.className`, and `.variable` rules for every AST-extracted `next/font/local`
// declaration. esbuild resolves every `url(...)` via its native `file` loader, automatically
// hashing, deduplicating, copying font files to `static/_nn/assets/`, and rewriting URLs.
func nextFontsPlugin(projectDir string, fonts []understand.LocalFontSpec) api.Plugin {
	return api.Plugin{
		Name: "nn-local-fonts",
		Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: `^@native-next/fonts\.css$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				return api.OnResolveResult{
					Path:      "@native-next/fonts.css",
					Namespace: "nn-fonts",
				}, nil
			})
			build.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "nn-fonts"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				contents := renderLocalFontsCSS(projectDir, fonts)
				return api.OnLoadResult{
					Contents:   &contents,
					Loader:     api.LoaderCSS,
					ResolveDir: projectDir,
				}, nil
			})
		},
	}
}

// cssNodeModulesAssetPlugin resolves relative CSS `url(...)` assets (e.g. `fonts/KaTeX_*.woff2`)
// that were inlined by `@tailwindcss/cli` from `node_modules` packages into the staged `globals.css`
// without rewriting their relative paths.
func cssNodeModulesAssetPlugin(projectDir string) api.Plugin {
	return api.Plugin{
		Name: "nn-css-nm-assets",
		Setup: func(build api.PluginBuild) {
			nmDir := filepath.Join(projectDir, "node_modules")
			var mu sync.RWMutex
			cache := map[string]string{}
			var pkgDirs []string
			var scanned bool

			build.OnResolve(api.OnResolveOptions{Filter: `\.(woff2?|ttf|otf|eot|svg|png|jpe?g|gif|webp|avif)(\?.*)?$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				if args.Kind != api.ResolveCSSURLToken {
					return api.OnResolveResult{}, nil
				}
				raw := args.Path
				if strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "data:") {
					return api.OnResolveResult{}, nil
				}
				cleanRel := raw
				if q := strings.IndexAny(cleanRel, "?#"); q != -1 {
					cleanRel = cleanRel[:q]
				}
				// If it already resolves relative to args.ResolveDir, let esbuild handle it normally.
				if args.ResolveDir != "" {
					cand := filepath.Clean(filepath.Join(args.ResolveDir, filepath.FromSlash(cleanRel)))
					if info, err := os.Stat(cand); err == nil && !info.IsDir() {
						return api.OnResolveResult{}, nil
					}
				}
				mu.RLock()
				if hit, ok := cache[cleanRel]; ok {
					mu.RUnlock()
					if hit != "" {
						return api.OnResolveResult{Path: hit}, nil
					}
					return api.OnResolveResult{}, nil
				}
				mu.RUnlock()

				mu.Lock()
				if !scanned {
					scanned = true
					if ents, err := os.ReadDir(nmDir); err == nil {
						for _, e := range ents {
							if !e.IsDir() {
								continue
							}
							name := e.Name()
							if strings.HasPrefix(name, "@") {
								if subs, err2 := os.ReadDir(filepath.Join(nmDir, name)); err2 == nil {
									for _, s := range subs {
										if s.IsDir() {
											pkgDirs = append(pkgDirs, filepath.Join(nmDir, name, s.Name()))
										}
									}
								}
							} else {
								pkgDirs = append(pkgDirs, filepath.Join(nmDir, name))
							}
						}
					}
				}
				found := ""
				relFS := filepath.FromSlash(cleanRel)
				for _, pd := range pkgDirs {
					for _, sub := range []string{"dist", "", "assets", "build", "css"} {
						cand := filepath.Join(pd, sub, relFS)
						if info, err := os.Stat(cand); err == nil && !info.IsDir() {
							found = cand
							break
						}
					}
					if found != "" {
						break
					}
				}
				cache[cleanRel] = found
				mu.Unlock()
				if found != "" {
					return api.OnResolveResult{Path: found}, nil
				}
				return api.OnResolveResult{}, nil
			})
		},
	}
}

// stagedRelativeFilesPlugin maps relative `.json` imports from staged `.ts` modules back to
// the original project tree (`scanRoot` / `projectDir`) when the target file lives outside
// the staged copy (e.g. `./data.json`, `../../package.json`), and provides a minimal `react-is`
// fallback if a package like `recharts` imports `react-is` without installing it.
func stagedRelativeFilesPlugin(projectDir, scanRoot, stageRoot string) api.Plugin {
	return api.Plugin{
		Name: "nn-staged-relative-files",
		Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: `^\.\.?/.*\.json$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				if stageRoot == "" || scanRoot == "" || args.ResolveDir == "" {
					return api.OnResolveResult{}, nil
				}
				relDir, err := filepath.Rel(stageRoot, args.ResolveDir)
				if err != nil || strings.HasPrefix(relDir, "..") {
					return api.OnResolveResult{}, nil
				}
				origDir := filepath.Join(scanRoot, relDir)
				cand := filepath.Clean(filepath.Join(origDir, filepath.FromSlash(args.Path)))
				if info, statErr := os.Stat(cand); statErr == nil && !info.IsDir() {
					return api.OnResolveResult{Path: cand}, nil
				}
				return api.OnResolveResult{}, nil
			})
			build.OnResolve(api.OnResolveOptions{Filter: `^react-is$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				if _, err := os.Stat(filepath.Join(projectDir, "node_modules", "react-is")); err == nil {
					return api.OnResolveResult{}, nil
				}
				return api.OnResolveResult{Path: "react-is", Namespace: "nn-react-is"}, nil
			})
			build.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "nn-react-is"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				code := `import { Fragment, isValidElement } from "@native-next/react-compat";
export const isElement = isValidElement;
export const isFragment = (x) => Boolean(x && x.type === Fragment);
export const isValidElementType = (t) => typeof t === "string" || typeof t === "function" || (t && typeof t === "object");
export default { isElement, isFragment, isValidElementType };`
				return api.OnLoadResult{Contents: &code, Loader: api.LoaderJS}, nil
			})
		},
	}
}

// staticImagePlugin offloads static ES image imports (`import logo from "./logo.png"`)
// to esbuild's native `file` loader while wrapping the emitted URL in Next.js's
// `{ src, width, height }` StaticImageData shape.
func staticImagePlugin(scanRoot, stageRoot string) api.Plugin {
	return api.Plugin{
		Name: "nn-static-images",
		Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: `\.(png|jpe?g|gif|webp|avif|ico|svg)(\?__nn_raw_asset)?$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				// Let CSS `url(...)` and our internal `?__nn_raw_asset` pass directly to esbuild's file loader.
				if strings.HasSuffix(args.Path, "?__nn_raw_asset") {
					clean := strings.TrimSuffix(args.Path, "?__nn_raw_asset")
					return api.OnResolveResult{Path: clean}, nil
				}
				if args.Kind != api.ResolveJSImportStatement && args.Kind != api.ResolveJSDynamicImport && args.Kind != api.ResolveJSRequireCall {
					return api.OnResolveResult{}, nil
				}
				if !strings.HasPrefix(args.Path, ".") && !filepath.IsAbs(args.Path) {
					return api.OnResolveResult{}, nil
				}
				var candidate string
				if filepath.IsAbs(args.Path) {
					candidate = filepath.Clean(args.Path)
				} else {
					candidate = filepath.Clean(filepath.Join(args.ResolveDir, filepath.FromSlash(args.Path)))
				}
				// If importing from staged dir, map back to original scanRoot (supporting `../` traversals outside src/).
				if _, err := os.Stat(candidate); err != nil && stageRoot != "" && scanRoot != "" && args.ResolveDir != "" {
					if relDir, relErr := filepath.Rel(stageRoot, args.ResolveDir); relErr == nil && !strings.HasPrefix(relDir, "..") {
						orig := filepath.Clean(filepath.Join(scanRoot, relDir, filepath.FromSlash(args.Path)))
						if _, statErr := os.Stat(orig); statErr == nil {
							candidate = orig
						}
					}
				}
				if _, err := os.Stat(candidate); err != nil {
					return api.OnResolveResult{}, nil
				}
				return api.OnResolveResult{
					Path:      candidate,
					Namespace: "nn-static-img",
				}, nil
			})
			build.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "nn-static-img"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				w, h := 0, 0
				if f, err := os.Open(args.Path); err == nil {
					if cfg, _, decErr := image.DecodeConfig(f); decErr == nil {
						w, h = cfg.Width, cfg.Height
					}
					_ = f.Close()
				}
				code := fmt.Sprintf("import _src from %q;\nexport default { src: _src, width: %d, height: %d };\n", filepath.ToSlash(args.Path)+"?__nn_raw_asset", w, h)
				return api.OnLoadResult{
					Contents: &code,
					Loader:   api.LoaderJS,
				}, nil
			})
		},
	}
}

type esbuildMetafile struct {
	Outputs map[string]struct {
		Inputs map[string]struct {
			BytesInOutput int `json:"bytesInOutput"`
		} `json:"inputs"`
	} `json:"outputs"`
}

// extractFontPreloads reads esbuild's Metafile JSON to find the exact content-hashed
// `/_nn/assets/...` URLs emitted for every `next/font/local` entry with `preload: true`.
func extractFontPreloads(metafileJSON, nnDir string, fonts []understand.LocalFontSpec) []vercel.FontPreload {
	if metafileJSON == "" || len(fonts) == 0 {
		return nil
	}
	want := map[string]bool{}
	for _, f := range fonts {
		if !f.Preload {
			continue
		}
		for _, s := range f.Src {
			want[strings.ToLower(filepath.Clean(s.AbsPath))] = true
		}
	}
	if len(want) == 0 {
		return nil
	}
	var mf esbuildMetafile
	if err := json.Unmarshal([]byte(metafileJSON), &mf); err != nil {
		return nil
	}
	cwd, _ := os.Getwd()
	seen := map[string]bool{}
	var preloads []vercel.FontPreload
	for outPath, info := range mf.Outputs {
		outAbs := outPath
		if !filepath.IsAbs(outAbs) {
			outAbs = filepath.Join(cwd, filepath.FromSlash(outPath))
		}
		relOut, err := filepath.Rel(nnDir, outAbs)
		if err != nil || strings.HasPrefix(relOut, "..") {
			continue
		}
		for inPath := range info.Inputs {
			inAbs := inPath
			if !filepath.IsAbs(inAbs) {
				inAbs = filepath.Join(cwd, filepath.FromSlash(inPath))
			}
			key := strings.ToLower(filepath.Clean(inAbs))
			if want[key] {
				href := "/_nn/" + filepath.ToSlash(relOut)
				if !seen[href] {
					seen[href] = true
					preloads = append(preloads, vercel.FontPreload{
						Href: href,
						Type: fontMIME(inAbs),
					})
				}
			}
		}
	}
	return preloads
}
