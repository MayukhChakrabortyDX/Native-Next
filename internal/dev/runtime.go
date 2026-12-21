package dev

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/joho/godotenv"
)

type vercelConfig struct {
	Routes []struct {
		Src     string            `json:"src"`
		Dest    string            `json:"dest"`
		Headers map[string]string `json:"headers"`
		Handle  string            `json:"handle"`
		Status  int               `json:"status"`
	} `json:"routes"`
}

type configRouteRule struct {
	re         *regexp.Regexp
	paramNames []string
	status     int
	headers    map[string]string
}

var pathParamTokenRe = regexp.MustCompile(`/:([A-Za-z_][A-Za-z0-9_]*)([*+?])?`)

func compileConfigSrc(src string) (*regexp.Regexp, []string, error) {
	if src == "" {
		return nil, nil, fmt.Errorf("empty route src")
	}
	isFullRegex := strings.HasPrefix(src, "^") || strings.Contains(src, "(") || strings.Contains(src, "\\") || strings.Contains(src, ".*")
	if isFullRegex {
		expr := src
		if !strings.HasPrefix(expr, "^") {
			expr = "^" + expr
		}
		if !strings.HasSuffix(expr, "$") {
			expr = expr + "$"
		}
		re, err := regexp.Compile(expr)
		return re, nil, err
	}

	var paramNames []string
	var buf strings.Builder
	buf.WriteByte('^')
	last := 0
	for _, loc := range pathParamTokenRe.FindAllStringSubmatchIndex(src, -1) {
		literal := src[last:loc[0]]
		buf.WriteString(regexp.QuoteMeta(literal))
		name := src[loc[2]:loc[3]]
		mod := ""
		if loc[4] >= 0 && loc[5] >= 0 {
			mod = src[loc[4]:loc[5]]
		}
		paramNames = append(paramNames, name)
		switch mod {
		case "*":
			buf.WriteString("(?:/(.*))?")
		case "+":
			buf.WriteString("/(.+)")
		case "?":
			buf.WriteString("(?:/([^/]+))?")
		default:
			buf.WriteString("/([^/]+)")
		}
		last = loc[1]
	}
	buf.WriteString(regexp.QuoteMeta(src[last:]))
	buf.WriteByte('$')
	re, err := regexp.Compile(buf.String())
	return re, paramNames, err
}

func loadConfigRules(outDir string) []configRouteRule {
	raw, err := os.ReadFile(filepath.Join(outDir, "config.json"))
	if err != nil {
		return nil
	}
	var cfg vercelConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil
	}
	var out []configRouteRule
	for _, r := range cfg.Routes {
		if r.Handle != "" || r.Src == "" {
			continue
		}
		isRedirect := r.Status >= 300 && r.Status < 400
		isHeaders := r.Status == 0 && len(r.Headers) > 0 && r.Dest == ""
		if !isRedirect && !isHeaders {
			continue
		}
		re, paramNames, err := compileConfigSrc(r.Src)
		if err != nil {
			continue
		}
		hdrs := make(map[string]string, len(r.Headers))
		for k, v := range r.Headers {
			hdrs[k] = v
		}
		out = append(out, configRouteRule{
			re:         re,
			paramNames: paramNames,
			status:     r.Status,
			headers:    hdrs,
		})
	}
	return out
}

func expandRedirectLocation(template string, matches []string, paramNames []string) string {
	out := template
	for i, name := range paramNames {
		if i+1 < len(matches) {
			out = strings.ReplaceAll(out, ":"+name+"*", matches[i+1])
			out = strings.ReplaceAll(out, ":"+name+"+", matches[i+1])
			out = strings.ReplaceAll(out, ":"+name+"?", matches[i+1])
			out = strings.ReplaceAll(out, ":"+name, matches[i+1])
		}
	}
	if strings.Contains(out, "$") {
		for i := len(matches) - 1; i >= 1; i-- {
			out = strings.ReplaceAll(out, fmt.Sprintf("$%d", i), matches[i])
		}
	}
	return out
}

// applyConfigRules evaluates `config.json` header and redirect rules for the request.
// Returns true if a redirect response was written and request handling should stop.
func applyConfigRules(w http.ResponseWriter, r *http.Request, rules []configRouteRule) bool {
	for _, rule := range rules {
		m := rule.re.FindStringSubmatch(r.URL.Path)
		if m == nil {
			continue
		}
		if rule.status >= 300 && rule.status < 400 {
			for k, v := range rule.headers {
				if strings.EqualFold(k, "location") {
					v = expandRedirectLocation(v, m, rule.paramNames)
				}
				w.Header().Set(k, v)
			}
			w.WriteHeader(rule.status)
			return true
		}
		for k, v := range rule.headers {
			w.Header().Set(k, v)
		}
	}
	return false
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

type funcRoute struct {
	re      *regexp.Regexp
	funcDir string
	entry   string
	params  []funcParamSpec
}

type fnRunner struct {
	runtime         string
	bin             string
	outDir          string
	middlewareEntry string
	routes          []funcRoute

	mu         sync.Mutex
	cmd        *exec.Cmd
	workerURL  *url.URL
	proxy      *httputil.ReverseProxy
	httpClient *http.Client
}

// ValidateRuntime checks that rt is empty or one of "node", "deno", "bun".
func ValidateRuntime(rt string) (string, error) {
	rt = strings.ToLower(strings.TrimSpace(rt))
	switch rt {
	case "", "node", "deno", "bun":
		return rt, nil
	default:
		return "", fmt.Errorf("invalid --rt %q: expected node, deno, or bun", rt)
	}
}

func newFnRunner(outDir, rt string) (*fnRunner, error) {
	bin, err := exec.LookPath(rt)
	if err != nil {
		return nil, fmt.Errorf("runtime %q not found in PATH", rt)
	}
	raw, err := os.ReadFile(filepath.Join(outDir, "config.json"))
	if err != nil {
		return nil, fmt.Errorf("read %s/config.json: %w", outDir, err)
	}
	var cfg vercelConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse config.json: %w", err)
	}

	// Load dynamic param specs if emitted by vercel.WriteConfig.
	paramsByDest := map[string][]funcParamSpec{}
	if fmRaw, fmErr := os.ReadFile(filepath.Join(outDir, "functions", "_nn_functions.json")); fmErr == nil {
		var entries []funcMetaEntry
		if json.Unmarshal(fmRaw, &entries) == nil {
			for _, e := range entries {
				paramsByDest[e.Dest] = e.Params
			}
		}
	}

	var routes []funcRoute
	for _, r := range cfg.Routes {
		if r.Dest == "" || strings.HasPrefix(r.Dest, "/_nn/") || (!strings.Contains(r.Dest, "api/") && !strings.Contains(r.Dest, "action") && !strings.HasPrefix(r.Dest, "/_rsc/") && !strings.HasSuffix(r.Dest, ".txt") && !strings.HasSuffix(r.Dest, ".xml")) {
			continue
		}
		funcDir := filepath.Join(outDir, "functions", filepath.FromSlash(strings.TrimPrefix(r.Dest, "/"))+".func")
		entry := ""
		for _, name := range []string{"index.mjs", "index.js"} {
			cand := filepath.Join(funcDir, name)
			if info, statErr := os.Stat(cand); statErr == nil && !info.IsDir() {
				entry = cand
				break
			}
		}
		if entry == "" {
			continue
		}
		re, err := regexp.Compile(r.Src)
		if err != nil {
			continue
		}
		routes = append(routes, funcRoute{
			re:      re,
			funcDir: funcDir,
			entry:   entry,
			params:  paramsByDest[r.Dest],
		})
	}

	mwEntry := ""
	for _, name := range []string{"index.js", "index.mjs"} {
		cand := filepath.Join(outDir, "functions", "_middleware.func", name)
		if info, statErr := os.Stat(cand); statErr == nil && !info.IsDir() {
			mwEntry = cand
			break
		}
	}

	fr := &fnRunner{
		runtime:         rt,
		bin:             bin,
		outDir:          outDir,
		middlewareEntry: mwEntry,
		routes:          routes,
		httpClient: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	if err := fr.ensureWorker(); err != nil {
		return nil, err
	}
	return fr, nil
}

func (fr *fnRunner) match(urlPath string) (funcRoute, map[string]any, bool) {
	for _, r := range fr.routes {
		m := r.re.FindStringSubmatch(urlPath)
		if m == nil {
			continue
		}
		params := extractRouteParams(m, r.params)
		return r, params, true
	}
	return funcRoute{}, nil, false
}

func extractRouteParams(matches []string, specs []funcParamSpec) map[string]any {
	if len(specs) == 0 || len(matches) <= 1 {
		return nil
	}
	out := make(map[string]any, len(specs))
	for i, sp := range specs {
		if i+1 >= len(matches) {
			break
		}
		raw := matches[i+1]
		if sp.CatchAll {
			trimmed := strings.Trim(raw, "/")
			if trimmed == "" {
				out[sp.Name] = []string{}
			} else {
				parts := strings.Split(trimmed, "/")
				for j, p := range parts {
					if dec, err := url.PathUnescape(p); err == nil {
						parts[j] = dec
					}
				}
				out[sp.Name] = parts
			}
		} else {
			if dec, err := url.PathUnescape(raw); err == nil {
				out[sp.Name] = dec
			} else {
				out[sp.Name] = raw
			}
		}
	}
	return out
}

// Persistent cross-runtime ESM HTTP worker (Node 22 / Bun / Deno).
// - Caches imported route & middleware modules in memory (sub-ms dispatch).
// - Wraps every request in AsyncLocalStorage so zero-arg `cookies()` and `headers()` work.
// - Streams Web Response ReadableStream bodies directly (SSE / text/event-stream works live).
// - Preserves multi-value Set-Cookie headers via Headers.getSetCookie().
const jsWorkerScript = `
import http from "node:http";
import { AsyncLocalStorage } from "node:async_hooks";
import { pathToFileURL } from "node:url";

const reqStore = new AsyncLocalStorage();
globalThis.__nnReqStore = reqStore;

const modCache = new Map();
async function loadMod(entry) {
  let m = modCache.get(entry);
  if (!m) {
    m = await import(pathToFileURL(entry).href);
    modCache.set(entry, m);
  }
  return m;
}

function attachNextRequest(webReq, rawUrl, cookieHeader) {
  const parsedUrl = new URL(rawUrl);
  Object.defineProperty(webReq, "nextUrl", { value: parsedUrl, enumerable: true, configurable: true });
  let cookieList = [];
  const cookieMap = new Map();
  for (const part of (cookieHeader || "").split(";")) {
    const idx = part.indexOf("=");
    if (idx > 0) {
      const k = part.slice(0, idx).trim();
      let v = part.slice(idx + 1).trim();
      try { v = decodeURIComponent(v); } catch {}
      cookieMap.set(k, v);
      const existing = cookieList.find((c) => c.name === k);
      if (existing) existing.value = v;
      else cookieList.push({ name: k, value: v });
    }
  }
  const syncCookieHeader = () => {
    if (cookieList.length === 0) {
      webReq.headers.delete("cookie");
    } else {
      webReq.headers.set(
        "cookie",
        cookieList.map((c) => c.name + "=" + encodeURIComponent(c.value)).join("; ")
      );
    }
  };
  const cookieApi = {
    get: (name) => cookieMap.has(name) ? { name, value: cookieMap.get(name) } : undefined,
    has: (name) => cookieMap.has(name),
    getAll: () => cookieList.slice(),
    set: (name, value) => {
      const k = typeof name === "object" && name !== null ? String(name.name) : String(name);
      const v = typeof name === "object" && name !== null ? String(name.value ?? "") : String(value ?? "");
      cookieMap.set(k, v);
      const existing = cookieList.find((c) => c.name === k);
      if (existing) existing.value = v;
      else cookieList.push({ name: k, value: v });
      syncCookieHeader();
      return cookieApi;
    },
    delete: (name) => {
      const names = Array.isArray(name)
        ? name.map((n) => (typeof n === "object" && n !== null ? String(n.name) : String(n)))
        : [typeof name === "object" && name !== null ? String(name.name) : String(name)];
      let changed = false;
      for (const k of names) {
        if (cookieMap.delete(k)) changed = true;
      }
      if (changed) {
        cookieList = cookieList.filter((c) => cookieMap.has(c.name));
        syncCookieHeader();
      }
      return changed;
    },
  };
  Object.defineProperty(webReq, "cookies", {
    value: cookieApi,
    enumerable: true,
    configurable: true,
  });
}

function matcherToRegExp(pattern) {
  if (pattern instanceof RegExp) return pattern;
  const s = String(pattern || "");
  if (!s) return /^$/;
  const isFullRegex = /\(\?[=!:<]/.test(s) || /\.\*/.test(s) || /\\\./.test(s) || s.startsWith("^");
  if (isFullRegex) {
    const expr = (s.startsWith("^") ? "" : "^") + s + (s.endsWith("$") ? "" : "$");
    return new RegExp(expr);
  }
  const saved = [];
  let expr = s.replace(/:([A-Za-z_][A-Za-z0-9_]*)\(([^)]+)\)/g, (_m, _name, re) => {
    const tok = "\u0000" + saved.length + "\u0000";
    saved.push("(" + re + ")");
    return tok;
  });
  expr = expr.replace(/\\\.|\./g, (m) => (m === "\\." ? m : "\\."));
  expr = expr.replace(/\/:([A-Za-z_][A-Za-z0-9_]*)\*/g, "(?:/(.*))?");
  expr = expr.replace(/\/:([A-Za-z_][A-Za-z0-9_]*)\+/g, "/(.+)");
  expr = expr.replace(/\/:([A-Za-z_][A-Za-z0-9_]*)\?/g, "(?:/([^/]+))?");
  expr = expr.replace(/\/:([A-Za-z_][A-Za-z0-9_]*)/g, "/([^/]+)");
  expr = expr.replace(/:([A-Za-z_][A-Za-z0-9_]*)\*/g, "(.*)");
  expr = expr.replace(/:([A-Za-z_][A-Za-z0-9_]*)\+/g, "(.+)");
  expr = expr.replace(/:([A-Za-z_][A-Za-z0-9_]*)\?/g, "([^/]*)");
  expr = expr.replace(/:([A-Za-z_][A-Za-z0-9_]*)/g, "([^/]+)");
  expr = expr.replace(/\u0000(\d+)\u0000/g, (_m, i) => saved[Number(i)]);
  if (!expr.startsWith("^")) expr = "^" + expr;
  if (!expr.endsWith("$")) expr = expr + "$";
  return new RegExp(expr);
}

function matchCondition(cond, webReq, parsedUrl) {
  if (!cond || !cond.type) return false;
  let val;
  switch (cond.type) {
    case "header":
      val = webReq.headers.get(String(cond.key || "").toLowerCase());
      if (val === null) return false;
      break;
    case "cookie": {
      const c = webReq.cookies && webReq.cookies.get(String(cond.key || ""));
      if (!c) return false;
      val = c.value;
      break;
    }
    case "query":
      if (!parsedUrl.searchParams.has(String(cond.key || ""))) return false;
      val = parsedUrl.searchParams.get(String(cond.key || ""));
      break;
    case "host":
      val = webReq.headers.get("host") || parsedUrl.host || "";
      break;
    default:
      return false;
  }
  if (cond.value === undefined) return true;
  try {
    return new RegExp("^(?:" + String(cond.value) + ")$").test(String(val));
  } catch {
    return String(val) === String(cond.value);
  }
}

function matchesMiddlewareConfig(matcher, webReq, parsedUrl) {
  if (matcher === undefined || matcher === null) return true;
  const list = Array.isArray(matcher) ? matcher : [matcher];
  if (list.length === 0) return false;
  const pathname = parsedUrl.pathname;
  for (const entry of list) {
    try {
      if (typeof entry === "string" || entry instanceof RegExp) {
        if (matcherToRegExp(entry).test(pathname)) return true;
      } else if (entry && typeof entry === "object") {
        let re;
        if (typeof entry.regexp === "string" && entry.regexp) {
          const rs = entry.regexp;
          re = new RegExp((rs.startsWith("^") ? "" : "^") + rs + (rs.endsWith("$") ? "" : "$"));
        } else if (entry.source !== undefined) {
          re = matcherToRegExp(entry.source);
        } else {
          continue;
        }
        if (!re.test(pathname)) continue;
        if (Array.isArray(entry.has) && !entry.has.every((c) => matchCondition(c, webReq, parsedUrl))) continue;
        if (Array.isArray(entry.missing) && !entry.missing.every((c) => !matchCondition(c, webReq, parsedUrl))) continue;
        return true;
      }
    } catch {}
  }
  return false;
}

const HOP_BY_HOP = new Set([
  "connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
  "te", "trailers", "transfer-encoding", "upgrade",
]);

function writeWebResponse(nodeRes, webRes, extraCookies) {
  const setCookies = typeof webRes.headers.getSetCookie === "function" ? webRes.headers.getSetCookie() : [];
  const allCookies = [...setCookies, ...(extraCookies || [])];
  webRes.headers.forEach((v, k) => {
    const lk = k.toLowerCase();
    if (lk === "set-cookie" || HOP_BY_HOP.has(lk)) return;
    nodeRes.setHeader(k, v);
  });
  if (allCookies.length > 0) {
    nodeRes.setHeader("set-cookie", allCookies);
  }
  nodeRes.statusCode = webRes.status || 200;
  if (!webRes.body) {
    nodeRes.end();
    return;
  }
  (async () => {
    try {
      const reader = webRes.body.getReader();
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        if (nodeRes.writableEnded || nodeRes.destroyed) {
          try { await reader.cancel(); } catch {}
          break;
        }
        nodeRes.write(value);
      }
      if (!nodeRes.writableEnded) nodeRes.end();
    } catch {
      if (!nodeRes.writableEnded) nodeRes.end();
    }
  })();
}

const server = http.createServer(async (nodeReq, nodeRes) => {
  const entry = nodeReq.headers["x-nn-entry"];
  const isMiddleware = nodeReq.headers["x-nn-middleware"] === "1";
  const origUrl = nodeReq.headers["x-nn-orig-url"] || ("http://localhost" + (nodeReq.url || "/"));
  let params = {};
  if (nodeReq.headers["x-nn-params"]) {
    try { params = JSON.parse(String(nodeReq.headers["x-nn-params"])); } catch {}
  }
  if (!entry) {
    nodeRes.statusCode = 400;
    nodeRes.end("missing x-nn-entry");
    return;
  }

  const chunks = [];
  for await (const c of nodeReq) chunks.push(c);
  const bodyBuf = chunks.length > 0 ? Buffer.concat(chunks) : undefined;

  const cleanHeaders = {};
  for (const [k, v] of Object.entries(nodeReq.headers)) {
    if (k.startsWith("x-nn-")) continue;
    if (v !== undefined) cleanHeaders[k] = Array.isArray(v) ? v.join(", ") : v;
  }

  const method = (nodeReq.method || "GET").toUpperCase();
  const webReq = new Request(String(origUrl), {
    method,
    headers: cleanHeaders,
    body: method === "GET" || method === "HEAD" ? undefined : bodyBuf,
  });
  attachNextRequest(webReq, String(origUrl), cleanHeaders["cookie"] || "");

  const store = { req: webReq, setCookies: [] };
  reqStore.run(store, async () => {
    try {
      const mod = await loadMod(String(entry));
      if (isMiddleware && mod.config && mod.config.matcher !== undefined) {
        if (!matchesMiddlewareConfig(mod.config.matcher, webReq, webReq.nextUrl)) {
          nodeRes.setHeader("x-middleware-next", "1");
          nodeRes.statusCode = 200;
          nodeRes.end();
          return;
        }
      }
      const webHandler = isMiddleware
        ? (mod.proxy || mod.middleware || mod.default)
        : mod[method];

      if (typeof webHandler === "function") {
        const res = await webHandler(webReq, { params: Promise.resolve(params) });
        if (!res) {
          nodeRes.setHeader("x-middleware-next", "1");
          if (store.setCookies.length > 0) nodeRes.setHeader("set-cookie", store.setCookies);
          nodeRes.statusCode = 200;
          nodeRes.end();
          return;
        }
        writeWebResponse(nodeRes, res, store.setCookies);
        return;
      }

      if (!isMiddleware && typeof mod.default === "function") {
        const fakeReq = {
          method,
          url: String(origUrl),
          headers: cleanHeaders,
          body: bodyBuf ? bodyBuf.toString("utf8") : "",
        };
        await mod.default(fakeReq, nodeRes);
        return;
      }

      nodeRes.statusCode = 405;
      nodeRes.setHeader("content-type", "text/plain");
      nodeRes.end("Method Not Allowed");
    } catch (err) {
      console.error("[ncc worker]", err);
      if (!nodeRes.headersSent) {
        nodeRes.statusCode = 500;
        nodeRes.setHeader("content-type", "text/plain");
        nodeRes.end(String(err && err.stack ? err.stack : err));
      } else if (!nodeRes.writableEnded) {
        nodeRes.end();
      }
    }
  });
});

server.listen(0, "127.0.0.1", () => {
  const addr = server.address();
  process.stdout.write("NN_WORKER_READY " + addr.port + "\n");
});
`

func (fr *fnRunner) ensureWorker() error {
	fr.mu.Lock()
	defer fr.mu.Unlock()
	if fr.cmd != nil && fr.cmd.Process != nil && fr.cmd.ProcessState == nil && fr.workerURL != nil {
		return nil
	}

	var cmd *exec.Cmd
	switch fr.runtime {
	case "node":
		cmd = exec.Command(fr.bin, "--input-type=module", "-e", jsWorkerScript)
	case "bun":
		cmd = exec.Command(fr.bin, "-e", jsWorkerScript)
	case "deno":
		cmd = exec.Command(fr.bin, "eval", "--allow-all", jsWorkerScript)
	default:
		return fmt.Errorf("unsupported runtime %q", fr.runtime)
	}
	cmd.Env = loadServerEnv(fr.outDir)
	cmd.Stderr = os.Stderr

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s worker: %w", fr.runtime, err)
	}

	readyCh := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "NN_WORKER_READY ") {
				readyCh <- strings.TrimSpace(strings.TrimPrefix(line, "NN_WORKER_READY "))
				// Drain remaining stdout so the worker never blocks on full pipe.
				for sc.Scan() {
					fmt.Println(sc.Text())
				}
				return
			}
		}
		errCh <- fmt.Errorf("%s worker exited before ready", fr.runtime)
	}()

	var port string
	select {
	case port = <-readyCh:
	case e := <-errCh:
		_ = cmd.Process.Kill()
		return e
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		return fmt.Errorf("%s worker startup timed out", fr.runtime)
	}

	target, err := url.Parse("http://127.0.0.1:" + port)
	if err != nil {
		_ = cmd.Process.Kill()
		return err
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	// Flush immediately on every chunk for SSE (`text/event-stream`) and streaming ReadableStreams.
	proxy.FlushInterval = -1

	fr.cmd = cmd
	fr.workerURL = target
	fr.proxy = proxy

	// Monitor worker exit so it auto-restarts if needed.
	go func() {
		_ = cmd.Wait()
		fr.mu.Lock()
		if fr.cmd == cmd {
			fr.cmd = nil
			fr.workerURL = nil
			fr.proxy = nil
		}
		fr.mu.Unlock()
	}()
	return nil
}

func isStaticAssetPath(urlPath string) bool {
	if strings.HasPrefix(urlPath, "/_nn/") || urlPath == "/favicon.ico" {
		return true
	}
	switch strings.ToLower(filepath.Ext(urlPath)) {
	case ".svg", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".woff", ".woff2", ".ttf", ".otf", ".css", ".js", ".mjs", ".map", ".txt", ".xml":
		return true
	}
	return false
}

func fullRequestURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s%s", scheme, r.Host, r.URL.RequestURI())
}

// runMiddleware executes `_middleware.func` on the persistent worker for non-asset requests.
// Returns handled=true if middleware sent a redirect or direct response.
func (fr *fnRunner) runMiddleware(w http.ResponseWriter, r *http.Request) bool {
	if fr.middlewareEntry == "" || isStaticAssetPath(r.URL.Path) {
		return false
	}
	if err := fr.ensureWorker(); err != nil {
		fmt.Fprintf(os.Stderr, "ncc start middleware error: %v\n", err)
		return false
	}

	bodyBytes, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	r.ContentLength = int64(len(bodyBytes))
	r.TransferEncoding = nil

	req, err := http.NewRequestWithContext(r.Context(), r.Method, fr.workerURL.String()+r.URL.RequestURI(), bytes.NewReader(bodyBytes))
	if err != nil {
		return false
	}
	for k, vals := range r.Header {
		if isHopByHopHeader(k) {
			continue
		}
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	req.Header.Set("X-NN-Entry", fr.middlewareEntry)
	req.Header.Set("X-NN-Middleware", "1")
	req.Header.Set("X-NN-Orig-URL", fullRequestURL(r))

	resp, err := fr.httpClient.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ncc start middleware error: %v\n", err)
		return false
	}
	defer resp.Body.Close()

	// Forward multi-value Set-Cookie headers.
	for _, sc := range resp.Header.Values("Set-Cookie") {
		w.Header().Add("Set-Cookie", sc)
	}

	if rw := resp.Header.Get("X-Middleware-Rewrite"); rw != "" {
		applyMiddlewareRequestOverrides(r, resp.Header)
		if parsed, parseErr := url.Parse(rw); parseErr == nil && parsed.Path != "" {
			r.URL.Path = parsed.Path
			if parsed.RawQuery != "" {
				r.URL.RawQuery = parsed.RawQuery
			}
		} else {
			r.URL.Path = rw
		}
		return false
	}
	if resp.Header.Get("X-Middleware-Next") == "1" {
		applyMiddlewareRequestOverrides(r, resp.Header)
		return false
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 && resp.Header.Get("Location") != "" {
		for k, vals := range resp.Header {
			if strings.EqualFold(k, "Set-Cookie") || isHopByHopHeader(k) {
				continue
			}
			for _, v := range vals {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		return true
	}
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 || len(respBody) > 0 {
		for k, vals := range resp.Header {
			if strings.EqualFold(k, "Set-Cookie") || isHopByHopHeader(k) {
				continue
			}
			for _, v := range vals {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(respBody)
		return true
	}
	return false
}

func applyMiddlewareRequestOverrides(r *http.Request, mwHeaders http.Header) {
	raw := mwHeaders.Get("X-Middleware-Override-Headers")
	if raw == "" {
		return
	}
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" || isHopByHopHeader(name) || strings.EqualFold(name, "content-length") {
			continue
		}
		overrideKey := "X-Middleware-Request-" + name
		if vals := mwHeaders.Values(overrideKey); len(vals) > 0 {
			r.Header.Del(name)
			for _, v := range vals {
				r.Header.Add(name, v)
			}
		}
	}
}

func isHopByHopHeader(k string) bool {
	switch strings.ToLower(k) {
	case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
		"te", "trailers", "transfer-encoding", "upgrade":
		return true
	}
	return false
}

// invoke proxies the request to the persistent JS worker with streaming support (FlushInterval = -1)
// and dynamic route params passed via X-NN-Params.
func (fr *fnRunner) invoke(w http.ResponseWriter, r *http.Request, route funcRoute, params map[string]any) {
	if err := fr.ensureWorker(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	r.Header.Set("X-NN-Entry", route.entry)
	r.Header.Set("X-NN-Orig-URL", fullRequestURL(r))
	if len(params) > 0 {
		if b, err := json.Marshal(params); err == nil {
			r.Header.Set("X-NN-Params", string(b))
		}
	}
	fr.proxy.ServeHTTP(w, r)
}

// loadServerEnv loads `.env*` files from the project root (or cwd) using godotenv
// in Next.js production precedence order, with process environment overriding file values.
func loadServerEnv(outDir string) []string {
	merged := map[string]string{}
	var roots []string
	if cwd, err := os.Getwd(); err == nil {
		roots = append(roots, cwd)
	}
	parent := filepath.Dir(outDir)
	if filepath.Base(parent) == ".vercel" {
		roots = append(roots, filepath.Dir(parent))
	} else {
		roots = append(roots, parent)
	}
	files := []string{".env", ".env.production", ".env.local", ".env.production.local"}
	for _, root := range roots {
		for _, name := range files {
			if vars, err := godotenv.Read(filepath.Join(root, name)); err == nil {
				for k, v := range vars {
					merged[k] = v
				}
			}
		}
	}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			merged[k] = v
		}
	}
	env := make([]string, 0, len(merged))
	for k, v := range merged {
		env = append(env, k+"="+v)
	}
	return env
}
