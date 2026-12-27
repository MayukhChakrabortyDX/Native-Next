package vercel

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mayukh/native-next/internal/understand/router"
)

// ImagesConfig maps Next.js `images` settings to Vercel Build Output API v3.
type ImagesConfig struct {
	Sizes       []int    `json:"sizes"`
	Domains     []string `json:"domains,omitempty"`
	MinimumTTL  int      `json:"minimumCacheTTL,omitempty"`
	Formats     []string `json:"formats,omitempty"`
}

// Config matches Vercel Build Output API v3 (`.vercel/output/config.json`).
type Config struct {
	Version int           `json:"version"`
	Routes  []RouteRule   `json:"routes"`
	Images  *ImagesConfig `json:"images,omitempty"`
}

// RouteRule represents a single entry in Vercel's v3 routing table.
type RouteRule struct {
	Src      string            `json:"src,omitempty"`
	Dest     string            `json:"dest,omitempty"`
	Headers  map[string]string `json:"headers,omitempty"`
	Handle   string            `json:"handle,omitempty"`
	Status   int               `json:"status,omitempty"`
	Continue bool              `json:"continue,omitempty"`
}

// FuncConfig matches `.vercel/output/functions/<name>.func/.vc-config.json`.
type FuncConfig struct {
	Runtime               string `json:"runtime"`
	Handler               string `json:"handler"`
	LauncherType          string `json:"launcherType"`
	ShouldAddHelpers      bool   `json:"shouldAddHelpers"`
	SupportsResponseStream bool  `json:"supportsResponseStreaming,omitempty"`
}

// RSCRouteConfig describes a server-rendered App Router page function for Vercel Build Output v3.
type RSCRouteConfig struct {
	ID         string
	URLPath    string
	Regex      string
	ParamNames []string
}

// WriteConfig writes `.vercel/output/config.json` (Build Output API v3),
// including immutable asset headers, `next.config.*` redirects/rewrites, API routes,
// Server Action RPC routes (`/_nn_action/*`), RSC server routes (`/_rsc/*`), and SPA fallback.
func WriteConfig(outDir string, m *router.Manifest, actionIDs []string, nextCfg *NextConfigRules, rscRoutes ...RSCRouteConfig) error {
	rules := []RouteRule{
		{
			Src: "/_nn/(.*)",
			Headers: map[string]string{
				"Cache-Control": "public, max-age=31536000, immutable",
			},
			Continue: true,
		},
		{
			Src: "^/_nn/(chunk|entry)-.*\\.js$",
			Headers: map[string]string{
				"Use-As-Dictionary": `match="/_nn/*.js", match-dest=("script")`,
				"Vary":              "Available-Dictionary",
			},
			Continue: true,
		},
	}

	if nextCfg != nil {
		rules = append(rules, nextCfg.Headers...)
		rules = append(rules, nextCfg.Redirects...)
	}

	rules = append(rules, RouteRule{Handle: "filesystem"})

	if nextCfg != nil {
		rules = append(rules, nextCfg.Rewrites...)
	}

	type funcParamSpec struct {
		Name     string `json:"name"`
		CatchAll bool   `json:"catchAll,omitempty"`
	}
	type funcMetaEntry struct {
		Src     string          `json:"src"`
		Dest    string          `json:"dest"`
		URLPath string          `json:"urlPath"`
		Params  []funcParamSpec `json:"params,omitempty"`
	}
	var funcMeta []funcMetaEntry

	// Map App Router API route handlers (`route.ts`) to Vercel Serverless Functions.
	for _, apiRoute := range m.APIRoutes {
		funcName := apiFuncName(apiRoute.URLPath)
		srcPattern := apiRoute.Regex
		if srcPattern == "" {
			srcPattern = apiPathRegex(apiRoute.URLPath)
		} else {
			srcPattern = strings.TrimSuffix(srcPattern, "$") + "/?$"
		}
		dest := "/_api/" + funcName
		rules = append(rules, RouteRule{
			Src:  srcPattern,
			Dest: dest,
		})
		var params []funcParamSpec
		for _, seg := range strings.Split(strings.Trim(apiRoute.URLPath, "/"), "/") {
			if strings.HasPrefix(seg, "[[...") && strings.HasSuffix(seg, "]]") {
				params = append(params, funcParamSpec{Name: seg[5 : len(seg)-2], CatchAll: true})
			} else if strings.HasPrefix(seg, "[...") && strings.HasSuffix(seg, "]") {
				params = append(params, funcParamSpec{Name: seg[4 : len(seg)-1], CatchAll: true})
			} else if strings.HasPrefix(seg, "[") && strings.HasSuffix(seg, "]") {
				params = append(params, funcParamSpec{Name: seg[1 : len(seg)-1]})
			}
		}
		funcMeta = append(funcMeta, funcMetaEntry{
			Src:     srcPattern,
			Dest:    dest,
			URLPath: apiRoute.URLPath,
			Params:  params,
		})
	}

	// Map `'use server'` Action RPC endpoints to Vercel Serverless Functions.
	for _, id := range actionIDs {
		rules = append(rules, RouteRule{
			Src:  "^/_nn_action/" + id + "$",
			Dest: "/_nn_action/" + id,
		})
	}

	// Map dynamic RSC Server Component routes to Vercel Serverless Functions.
	for _, rr := range rscRoutes {
		srcPattern := rr.Regex
		if srcPattern == "" {
			srcPattern = apiPathRegex(rr.URLPath)
		} else {
			srcPattern = strings.TrimSuffix(srcPattern, "$") + "/?$"
		}
		dest := "/_rsc/" + rr.ID
		rules = append(rules, RouteRule{
			Src:  srcPattern,
			Dest: dest,
		})
		var params []funcParamSpec
		for _, seg := range strings.Split(strings.Trim(rr.URLPath, "/"), "/") {
			if strings.HasPrefix(seg, "[[...") && strings.HasSuffix(seg, "]]") {
				params = append(params, funcParamSpec{Name: seg[5 : len(seg)-2], CatchAll: true})
			} else if strings.HasPrefix(seg, "[...") && strings.HasSuffix(seg, "]") {
				params = append(params, funcParamSpec{Name: seg[4 : len(seg)-1], CatchAll: true})
			} else if strings.HasPrefix(seg, "[") && strings.HasSuffix(seg, "]") {
				params = append(params, funcParamSpec{Name: seg[1 : len(seg)-1]})
			}
		}
		funcMeta = append(funcMeta, funcMetaEntry{
			Src:     srcPattern,
			Dest:    dest,
			URLPath: rr.URLPath,
			Params:  params,
		})
	}

	// SPA fallback for client-routed App Router pages (static & dynamic).
	rules = append(rules, RouteRule{
		Src:  "/.*",
		Dest: "/index.html",
	})

	cfg := Config{
		Version: 3,
		Routes:  rules,
	}
	if nextCfg != nil && nextCfg.Images {
		cfg.Images = &ImagesConfig{
			Sizes:      []int{640, 750, 828, 1080, 1200, 1920},
			MinimumTTL: 60,
			Formats:    []string{"image/webp", "image/avif"},
		}
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if len(funcMeta) > 0 {
		fnDir := filepath.Join(outDir, "functions")
		_ = os.MkdirAll(fnDir, 0o755)
		if fmData, fmErr := json.MarshalIndent(funcMeta, "", "  "); fmErr == nil {
			_ = os.WriteFile(filepath.Join(fnDir, "_nn_functions.json"), fmData, 0o644)
		}
	}
	return os.WriteFile(filepath.Join(outDir, "config.json"), data, 0o644)
}

// WriteActionFuncConfig creates `.vercel/output/functions/_nn_action/<id>.func/.vc-config.json`.
func WriteActionFuncConfig(outDir, actionID string) (string, error) {
	funcDir := filepath.Join(outDir, "functions", "_nn_action", actionID+".func")
	if err := os.MkdirAll(funcDir, 0o755); err != nil {
		return "", err
	}
	cfg := FuncConfig{
		Runtime:          "nodejs20.x",
		Handler:          "index.mjs",
		LauncherType:     "Nodejs",
		ShouldAddHelpers: true,
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(funcDir, ".vc-config.json"), data, 0o644); err != nil {
		return "", err
	}
	return funcDir, nil
}

// WriteRSCFuncConfig creates `.vercel/output/functions/_rsc/<id>.func/.vc-config.json`.
func WriteRSCFuncConfig(outDir, id string) (string, error) {
	funcDir := filepath.Join(outDir, "functions", "_rsc", id+".func")
	if err := os.MkdirAll(funcDir, 0o755); err != nil {
		return "", err
	}
	cfg := FuncConfig{
		Runtime:                "nodejs20.x",
		Handler:                "index.mjs",
		LauncherType:           "Nodejs",
		ShouldAddHelpers:       true,
		SupportsResponseStream: true,
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(funcDir, ".vc-config.json"), data, 0o644); err != nil {
		return "", err
	}
	return funcDir, nil
}

// WriteAPIFuncConfig creates `.vercel/output/functions/_api/<name>.func/.vc-config.json`.
func WriteAPIFuncConfig(outDir, urlPath string) (string, error) {
	funcName := apiFuncName(urlPath)
	funcDir := filepath.Join(outDir, "functions", "_api", funcName+".func")
	if err := os.MkdirAll(funcDir, 0o755); err != nil {
		return "", err
	}
	cfg := FuncConfig{
		Runtime:          "nodejs20.x",
		Handler:          "index.mjs",
		LauncherType:     "Nodejs",
		ShouldAddHelpers: true,
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(funcDir, ".vc-config.json"), data, 0o644); err != nil {
		return "", err
	}
	return funcDir, nil
}

// inlineDelegator is the compact single-handler root event delegator + numeric jump table
// (`h[id]`) + streaming SSR early-event replay queue + `swap(slotId, tmplId)` slot replacer.
// Uses dense integer keys (0, 1, 2...) instead of Map/string hashing for monomorphic O(1) dispatch.
const inlineDelegator = `<script>(()=>{const q=[],h=[],ev=["click","input","keydown","keyup","change","submit","pointerdown","pointerup"];const d=(e)=>{let n=e.target,cur=null;const p="$$"+e.type,a="nn"+e.type[0].toUpperCase()+e.type.slice(1);Object.defineProperty(e,"currentTarget",{configurable:true,get(){return cur}});try{while(n&&n!==document){if(n[p]){cur=n;n[p](e);if(e.cancelBubble)return}else if(n.dataset&&n.dataset[a]!==undefined){const id=+n.dataset[a],f=h[id];if(f){cur=n;f(e);if(e.cancelBubble)return}else{if(e.type==="submit")e.preventDefault();q.push([id,n,e]);return}}n=n.parentNode}}finally{cur=null}};for(let i=0;i<ev.length;i++)document.addEventListener(ev[i],d);window.__nn={h,q,reg(id,fn,el,type){h[id]=fn;if(el&&type)el["$$"+type]=fn;for(let i=0;i<q.length;i++){if(q[i][0]===id){fn(q.splice(i--,1)[0][2])}}},swap(sid,tid){const s=document.getElementById(sid),t=document.getElementById(tid);if(s&&t){s.replaceWith(t.content.cloneNode(true));t.remove()}}}})();</script>`

// FontPreload describes a `<link rel="preload" as="font">` entry discovered from esbuild's metafile.
type FontPreload struct {
	Href string `json:"href"`
	Type string `json:"type,omitempty"`
}

// WriteShellHTML writes pre-rendered HTML (with hydration markers) for a static route
// into `.vercel/output/static/<route>/index.html`.
func WriteShellHTML(staticDir, relFile, routePath, title, description, entryJS, entryCSS, bodyHTML string, preloads ...FontPreload) error {
	if title == "" {
		title = "Native Next App"
	}
	var preloadTags strings.Builder
	for _, fp := range preloads {
		if fp.Href == "" {
			continue
		}
		if fp.Type != "" {
			preloadTags.WriteString(fmt.Sprintf(`  <link rel="preload" href="%s" as="font" type="%s" crossorigin="anonymous">`+"\n", escapeAttr(fp.Href), escapeAttr(fp.Type)))
		} else {
			preloadTags.WriteString(fmt.Sprintf(`  <link rel="preload" href="%s" as="font" crossorigin="anonymous">`+"\n", escapeAttr(fp.Href)))
		}
	}
	var cssTag string
	if entryCSS != "" {
		cssTag = fmt.Sprintf(`  <link rel="stylesheet" href="%s">`+"\n", entryCSS)
	}
	var metaDesc string
	if description != "" {
		metaDesc = fmt.Sprintf(`  <meta name="description" content="%s">`+"\n", escapeAttr(description))
	}
	routeAttr := ""
	if bodyHTML != "" && routePath != "" {
		routeAttr = fmt.Sprintf(` data-nn-route="%s"`, escapeAttr(routePath))
	}

	html := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>%s</title>
%s%s%s  %s
</head>
<body>
  <div id="__nn"%s>%s</div>
  <script type="module" src="%s"></script>
</body>
</html>
`, escapeText(title), metaDesc, preloadTags.String(), cssTag, inlineDelegator, routeAttr, bodyHTML, entryJS)

	target := filepath.Join(staticDir, relFile)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, []byte(html), 0o644)
}

func apiPathRegex(urlPath string) string {
	segs := strings.Split(strings.Trim(urlPath, "/"), "/")
	var re []string
	for _, s := range segs {
		if strings.HasPrefix(s, "[...") && strings.HasSuffix(s, "]") {
			re = append(re, "(.+)")
		} else if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			re = append(re, "([^/]+)")
		} else if s != "" {
			re = append(re, s)
		}
	}
	return "^/" + strings.Join(re, "/") + "/?$"
}

func apiFuncName(urlPath string) string {
	s := strings.Trim(urlPath, "/")
	if s == "" {
		return "index"
	}
	s = strings.ReplaceAll(s, "/", "_")
	s = strings.ReplaceAll(s, "[", "_")
	s = strings.ReplaceAll(s, "]", "_")
	s = strings.ReplaceAll(s, ".", "_")
	return s
}

func escapeAttr(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "&", "&amp;"), `"`, "&quot;")
}

func escapeText(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}
