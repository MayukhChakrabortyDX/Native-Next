package dev

import (
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mayukh/native-next/internal/build"
)

func init() {
	// Ensure standard web asset MIME types regardless of host OS / Windows registry.
	for ext, typ := range map[string]string{
		".js":    "application/javascript; charset=utf-8",
		".mjs":   "application/javascript; charset=utf-8",
		".css":   "text/css; charset=utf-8",
		".svg":   "image/svg+xml",
		".woff2": "font/woff2",
		".woff":  "font/woff",
		".ttf":   "font/ttf",
		".otf":   "font/otf",
		".webp":  "image/webp",
		".avif":  "image/avif",
		".png":   "image/png",
		".jpg":   "image/jpeg",
		".jpeg":  "image/jpeg",
		".ico":   "image/x-icon",
		".json":  "application/json; charset=utf-8",
		".wasm":  "application/wasm",
	} {
		_ = mime.AddExtensionType(ext, typ)
	}
}

// Server serves a compiled Native Next app with automatic file-change rebuilds
// and zero-dependency Server-Sent Events (SSE) live reload.
func Server(projectDir string, port int) error {
	stats, err := build.Compile(projectDir)
	if err != nil {
		return err
	}
	staticDir := filepath.Join(stats.OutputDir, "static")
	fmt.Printf("nat dev: initial build in %s (%.2f KB js | %.2f KB css)\n",
		stats.Duration.Round(time.Millisecond), float64(stats.JSBytes)/1024, float64(stats.CSSBytes)/1024)

	var (
		mu      sync.Mutex
		clients = map[chan struct{}]struct{}{}
	)

	broadcast := func() {
		mu.Lock()
		defer mu.Unlock()
		for ch := range clients {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}

	// Lightweight polling watcher (zero external dependencies).
	go func() {
		prev := snapshotModTimes(stats.ProjectDir)
		for range time.Tick(400 * time.Millisecond) {
			next := snapshotModTimes(stats.ProjectDir)
			if !sameSnapshot(prev, next) {
				prev = next
				s, err := build.Compile(stats.ProjectDir)
				if err != nil {
					fmt.Fprintf(os.Stderr, "nat dev rebuild error: %v\n", err)
					continue
				}
				fmt.Printf("nat dev: rebuilt in %s (%.2f KB js | %.2f KB css)\n",
					s.Duration.Round(time.Millisecond), float64(s.JSBytes)/1024, float64(s.CSSBytes)/1024)
				broadcast()
			}
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/___nn_reload", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		ch := make(chan struct{}, 1)
		mu.Lock()
		clients[ch] = struct{}{}
		mu.Unlock()
		defer func() {
			mu.Lock()
			delete(clients, ch)
			mu.Unlock()
		}()
		flusher.Flush()
		for {
			select {
			case <-ch:
				fmt.Fprint(w, "data: reload\n\n")
				flusher.Flush()
			case <-r.Context().Done():
				return
			}
		}
	})

	reloadSnippet := `<script>new EventSource('/___nn_reload').onmessage=()=>location.reload();</script>`

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		clean := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		cand := filepath.Join(staticDir, clean)
		// Prevent path traversal (including Windows backslash separators).
		relCheck, relErr := filepath.Rel(staticDir, cand)
		if relErr != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			http.ServeFile(w, r, cand)
			return
		}
		// Route-level pre-rendered HTML or SPA fallback with injected live-reload snippet.
		htmlPath := filepath.Join(staticDir, clean, "index.html")
		if _, err := os.Stat(htmlPath); err != nil {
			htmlPath = filepath.Join(staticDir, "index.html")
		}
		raw, err := os.ReadFile(htmlPath)
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		body := strings.Replace(string(raw), "</body>", reloadSnippet+"</body>", 1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(body))
	})

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	fmt.Printf("nat dev: listening on http://%s\n", addr)
	return http.ListenAndServe(addr, mux)
}

// ServeStatic serves a pre-built Native Next / Vercel Build Output API v3 directory
// using the built-in persistent Node.js server worker for API routes, RSC pages,
// Server Actions, and middleware.
func ServeStatic(targetDir string, port int) error {
	return ServeStaticWithRuntime(targetDir, port, "node")
}

// ServeStaticWithRuntime serves a pre-built Native Next / Vercel Build Output API v3
// directory and optionally executes `.func` server functions via node, deno, or bun.
func ServeStaticWithRuntime(targetDir string, port int, rt string) error {
	rt, err := ValidateRuntime(rt)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(targetDir)
	if err != nil {
		return err
	}
	outDir := abs
	staticDir := filepath.Join(abs, "static")
	if info, statErr := os.Stat(staticDir); statErr != nil || !info.IsDir() {
		altOut := filepath.Join(abs, ".vercel", "output")
		alt := filepath.Join(altOut, "static")
		if info2, statErr2 := os.Stat(alt); statErr2 == nil && info2.IsDir() {
			outDir = altOut
			staticDir = alt
		} else {
			return fmt.Errorf("no built output found at %s (run `nat compile` first)", abs)
		}
	}

	var runner *fnRunner
	if rt != "" {
		runner, err = newFnRunner(outDir, rt)
		if err != nil {
			return err
		}
	}

	configRules := loadConfigRules(outDir)

	mux := newStaticHandler(staticDir, runner, configRules)

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	if runner != nil {
		fmt.Printf("nat start: serving %s at http://%s (runtime: %s, functions: %d, middleware: %v)\n", staticDir, addr, runner.runtime, len(runner.routes), runner.middlewareEntry != "")
	} else {
		fmt.Printf("nat start: serving %s at http://%s\n", staticDir, addr)
		if info, statErr := os.Stat(filepath.Join(outDir, "functions")); statErr == nil && info.IsDir() {
			fmt.Println("  tip: pass --rt node|bun|deno to execute server functions locally")
		}
	}
	return http.ListenAndServe(addr, mux)
}

func newStaticHandler(staticDir string, runner *fnRunner, configRules []configRouteRule) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if applyConfigRules(w, r, configRules) {
			return
		}
		// Resolve static file path early so `{ "handle": "filesystem" }` takes priority over
		// dynamic/catch-all RSC routes (matching Vercel Build Output API v3 & Next.js 16).
		clean := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		cand := filepath.Join(staticDir, clean)
		relCheck, relErr := filepath.Rel(staticDir, cand)
		if relErr != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.URL.Path != "/" {
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				if strings.HasPrefix(filepath.ToSlash(relCheck), "_nn/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
					if strings.HasSuffix(cand, ".js") && info.Size() >= 500 && w.Header().Get("Use-As-Dictionary") == "" {
						w.Header().Set("Use-As-Dictionary", `match="/_nn/*.js", match-dest=("script")`)
						w.Header().Add("Vary", "Available-Dictionary")
					}
				}
				http.ServeFile(w, r, cand)
				return
			}
		}
		if runner != nil {
			if runner.runMiddleware(w, r) {
				return
			}
			if route, params, ok := runner.match(r.URL.Path); ok {
				runner.invoke(w, r, route, params)
				return
			}
			if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/_nn_action/") {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"error":"Not Found"}`))
				return
			}
		} else if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/_nn_action/") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotImplemented)
			_, _ = w.Write([]byte(`{"error":"Server runtime disabled."}`))
			return
		}
		// Route-level pre-rendered HTML or SPA fallback.
		htmlPath := filepath.Join(staticDir, clean, "index.html")
		if _, err := os.Stat(htmlPath); err != nil {
			htmlPath = filepath.Join(staticDir, "index.html")
		}
		raw, err := os.ReadFile(htmlPath)
		if err != nil {
			notFoundPath := filepath.Join(staticDir, "404.html")
			if nf, nfErr := os.ReadFile(notFoundPath); nfErr == nil {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write(nf)
				return
			}
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(raw)
	})
	return mux
}

func snapshotModTimes(root string) map[string]int64 {
	out := map[string]int64{}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == "node_modules" || name == ".vercel" || name == ".next" || name == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		switch ext {
		case ".ts", ".tsx", ".js", ".jsx", ".css", ".json":
			if info, err := d.Info(); err == nil {
				out[path] = info.ModTime().UnixNano()
			}
		}
		return nil
	})
	return out
}

func sameSnapshot(a, b map[string]int64) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}
