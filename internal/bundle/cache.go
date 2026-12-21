package bundle

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// transformUseCache detects Next.js 16 `"use cache"` directives (file-level or function-level)
// using Microsoft's official TypeScript/tsc AST and wraps eligible async/sync functions with
// `__nnUseCache(cacheId, fn)` imported from `@native-next/server`.
func transformUseCache(filename, src string) (string, bool) {
	if !strings.Contains(src, "use cache") {
		return src, false
	}
	sf := tsshim.ParseFile(filename, src)
	if sf == nil {
		return src, false
	}
	fileDirective := tsshim.Directive(sf) == "use cache"
	var edits []tsshim.TextEdit
	if fileDirective {
		if ds, de, ok := tsshim.DirectiveSpan(sf); ok {
			edits = append(edits, tsshim.TextEdit{Start: ds, End: de, Text: ""})
		}
	}

	wrappedAny := false
	for _, fn := range tsshim.TopLevelFunctions(sf) {
		if fn.IsConstArrow {
			continue
		}
		_, _, fnHasDir := tsshim.BodyDirectiveSpan(sf, fn.Node, "use cache")
		if !fileDirective && !fnHasDir {
			continue
		}
		if fn.Start < 0 || fn.BodyEnd >= len(src) || fn.BodyStart >= fn.BodyEnd {
			continue
		}
		rawBody := src[fn.BodyStart+1 : fn.BodyEnd]
		if fnHasDir {
			if ds, de, ok := tsshim.BodyDirectiveSpan(sf, fn.Node, "use cache"); ok {
				relS := ds - (fn.BodyStart + 1)
				relE := de - (fn.BodyStart + 1)
				if relS >= 0 && relE <= len(rawBody) && relS < relE {
					rawBody = rawBody[:relS] + rawBody[relE:]
				}
			}
		}
		cacheID := filepath.ToSlash(filepath.Base(filename)) + ":" + fn.Name
		prefix := ""
		if fn.IsExported {
			prefix += "export "
		}
		if fn.IsDefault {
			prefix += "default "
		}
		asyncKw := ""
		if fn.IsAsync {
			asyncKw = "async "
		}
		var repl string
		if fn.IsDefault {
			repl = fmt.Sprintf(
				"export default __nnUseCache(%q, %sfunction %s(%s) {%s});",
				cacheID, asyncKw, fn.Name, fn.ParamsText, rawBody,
			)
		} else {
			repl = fmt.Sprintf(
				"%sconst %s = __nnUseCache(%q, %sfunction %s(%s) {%s});",
				prefix, fn.Name, cacheID, asyncKw, fn.Name, fn.ParamsText, rawBody,
			)
		}
		end := fn.BodyEnd + 1
		if fn.StmtEnd > end && fn.StmtEnd <= len(src) {
			end = fn.StmtEnd
		}
		edits = append(edits, tsshim.TextEdit{Start: fn.Start, End: end, Text: repl})
		wrappedAny = true
	}
	if !wrappedAny {
		return src, false
	}
	out := `import { __nnUseCache } from "@native-next/server";` + "\n" + tsshim.ApplyEdits(src, edits)
	return out, true
}

// useCachePlugin intercepts server `.ts`/`.tsx`/`.js`/`.jsx` files containing `"use cache"`
// and transforms them via transformUseCache before esbuild compiles them.
func useCachePlugin() api.Plugin {
	return api.Plugin{
		Name: "nn-use-cache",
		Setup: func(b api.PluginBuild) {
			b.OnLoad(api.OnLoadOptions{Filter: `\.(tsx|ts|jsx|js|mjs)$`, Namespace: "file"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				if strings.Contains(filepath.ToSlash(args.Path), "/node_modules/") {
					return api.OnLoadResult{}, nil
				}
				raw, err := os.ReadFile(args.Path)
				if err != nil {
					return api.OnLoadResult{}, nil
				}
				src := string(raw)
				if !strings.Contains(src, "use cache") {
					return api.OnLoadResult{}, nil
				}
				transformed, ok := transformUseCache(args.Path, src)
				if !ok {
					return api.OnLoadResult{}, nil
				}
				loader := api.LoaderTS
				switch strings.ToLower(filepath.Ext(args.Path)) {
				case ".tsx":
					loader = api.LoaderTSX
				case ".jsx":
					loader = api.LoaderJSX
				case ".js", ".mjs":
					loader = api.LoaderJS
				}
				return api.OnLoadResult{Contents: &transformed, Loader: loader}, nil
			})
		},
	}
}

// prerenderStaticParams executes an RSC bundle's exported `generateStaticParams()`
// (when present and `node` is available) and writes pre-rendered HTML for each static param set.
func prerenderStaticParams(funcEntry, urlPath, staticDir string) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		return
	}
	script := `
import { pathToFileURL } from "node:url";
const mod = await import(pathToFileURL(process.argv[1]).href);
if (typeof mod.generateStaticParams !== "function") process.exit(0);
const list = await mod.generateStaticParams();
if (!Array.isArray(list)) process.exit(0);
const out = [];
for (const params of list) {
  let resolved = process.argv[2];
  for (const [k, v] of Object.entries(params || {})) {
    const val = Array.isArray(v) ? v.map(encodeURIComponent).join("/") : encodeURIComponent(String(v));
    resolved = resolved.replace("[..." + k + "]", val).replace("[[..." + k + "]]", val).replace("[" + k + "]", val);
  }
  const req = new Request("http://127.0.0.1" + resolved);
  const res = await mod.GET(req, { params: Promise.resolve(params || {}) });
  if (res && res.status === 200) {
    out.push({ path: resolved, html: await res.text() });
  }
}
process.stdout.write(JSON.stringify(out));
`
	cmd := exec.Command(nodeBin, "--input-type=module", "-e", script, funcEntry, urlPath)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if cmd.Run() != nil || stdout.Len() == 0 {
		return
	}
	var pages []struct {
		Path string `json:"path"`
		HTML string `json:"html"`
	}
	if json.Unmarshal(stdout.Bytes(), &pages) != nil {
		return
	}
	for _, p := range pages {
		clean := strings.TrimPrefix(p.Path, "/")
		dst := filepath.Join(staticDir, filepath.FromSlash(clean), "index.html")
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err == nil {
			_ = os.WriteFile(dst, []byte(p.HTML), 0o644)
		}
	}
}
