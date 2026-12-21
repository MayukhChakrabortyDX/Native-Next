package dev

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mayukh/native-next/internal/build"
)

func writeTestFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func startTestRunner(t *testing.T, outDir string) *fnRunner {
	t.Helper()
	runner, err := newFnRunner(outDir, "node")
	if err != nil {
		t.Fatalf("newFnRunner failed: %v", err)
	}
	t.Cleanup(func() {
		if runner.cmd != nil && runner.cmd.Process != nil {
			_ = runner.cmd.Process.Kill()
		}
	})
	return runner
}

func TestMiddlewareMatcherRedirectsAndUnmatchedAPIAndConfigRules(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}

	proj := t.TempDir()
	outDir := filepath.Join(proj, "out")
	writeTestFiles(t, proj, map[string]string{
		"package.json": `{"name":"mw-parity","private":true}`,
		"next.config.ts": `
export default {
  async redirects() {
    return [
      { source: "/old-home", destination: "/new-home", permanent: false },
      { source: "/docs/:slug", destination: "/guides/:slug", permanent: true },
    ];
  },
  async headers() {
    return [
      {
        source: "/api/(.*)",
        headers: [{ key: "X-Config-Header", value: "from-next-config" }],
      },
    ];
  },
};
`,
		"src/proxy.ts": `
import { NextResponse } from "next/server";

export const config = {
  matcher: ["/((?!api|_next/static|_next/image|.*\\.(?:svg|png|jpg|jpeg|gif|webp|ico|woff2?)$).*)"],
};

export function proxy(request: any) {
  const { pathname } = request.nextUrl;
  if (pathname.startsWith("/api/")) {
    return NextResponse.redirect(new URL("/should-not-run-for-api", request.url));
  }
  if (pathname === "/dashboard") {
    return NextResponse.redirect(new URL("/signin", request.url));
  }
  return NextResponse.next();
}
`,
		"src/app/layout.tsx": `
export default function RootLayout({ children }: { children: any }) {
  return <html><body>{children}</body></html>;
}
`,
		"src/app/page.tsx": `
export default function Home() {
  return <h1>Home</h1>;
}
`,
		"src/app/signin/page.tsx": `
export default function SignIn() {
  return <h1>Sign In</h1>;
}
`,
		"src/app/dashboard/page.tsx": `
export default function Dashboard() {
  return <h1>Dashboard</h1>;
}
`,
		"src/app/api/hello/route.ts": `
import { NextResponse } from "next/server";
export async function GET() {
  return NextResponse.json({ ok: true });
}
`,
	})

	if _, err := build.CompileWithOptions(build.CompileOptions{ProjectDir: proj, OutDir: outDir}); err != nil {
		t.Fatalf("compile failed: %v", err)
	}

	runner := startTestRunner(t, outDir)
	configRules := loadConfigRules(outDir)
	handler := newStaticHandler(filepath.Join(outDir, "static"), runner, configRules)

	// (a1) config.matcher excludes /api/* -> middleware is skipped, /api/hello returns 200 JSON.
	{
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/api/hello", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		res := rec.Result()
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 || !strings.Contains(string(body), `"ok":true`) {
			t.Fatalf("expected /api/hello to bypass middleware and return 200 JSON, got %d body=%s loc=%q", res.StatusCode, string(body), res.Header.Get("Location"))
		}
		if got := res.Header.Get("X-Config-Header"); got != "from-next-config" {
			t.Fatalf("expected X-Config-Header=from-next-config from config.json headers rule, got %q", got)
		}
	}

	// (a2) config.matcher matches /dashboard -> middleware redirects 307 to /signin.
	{
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/dashboard", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		res := rec.Result()
		loc := res.Header.Get("Location")
		if res.StatusCode != 307 || !strings.HasSuffix(loc, "/signin") {
			t.Fatalf("expected /dashboard -> 307 /signin, got %d Location=%q", res.StatusCode, loc)
		}
	}

	// (c) Unmatched /api/* and /_nn_action/* return 404 JSON instead of index.html.
	for _, p := range []string{"/api/does-not-exist", "/_nn_action/nonexistent"} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000"+p, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		res := rec.Result()
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404 for %s, got %d body=%s", p, res.StatusCode, string(body))
		}
		if !strings.Contains(res.Header.Get("Content-Type"), "application/json") {
			t.Fatalf("expected application/json Content-Type for %s, got %q", p, res.Header.Get("Content-Type"))
		}
		if strings.Contains(string(body), "<!DOCTYPE html>") || !strings.Contains(string(body), `"error":"Not Found"`) {
			t.Fatalf("expected JSON 404 body for %s, got %s", p, string(body))
		}
	}

	// (d) next.config.ts redirects() rule in config.json returns 307/308 Location.
	{
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/old-home", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		res := rec.Result()
		if res.StatusCode != http.StatusTemporaryRedirect || res.Header.Get("Location") != "/new-home" {
			t.Fatalf("expected /old-home -> 307 /new-home, got %d Location=%q", res.StatusCode, res.Header.Get("Location"))
		}
	}
	{
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/docs/getting-started", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		res := rec.Result()
		if res.StatusCode != http.StatusPermanentRedirect || res.Header.Get("Location") != "/guides/getting-started" {
			t.Fatalf("expected /docs/getting-started -> 308 /guides/getting-started, got %d Location=%q", res.StatusCode, res.Header.Get("Location"))
		}
	}
}

func TestMiddlewareCookieMutationForwardedToDownstream(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}

	proj := t.TempDir()
	outDir := filepath.Join(proj, "out")
	writeTestFiles(t, proj, map[string]string{
		"package.json": `{"name":"mw-cookie-fwd","private":true}`,
		"src/proxy.ts": `
import { NextResponse } from "next/server";

export const config = {
  matcher: [
    "/api/session/:path*",
    {
      source: "/users/:id",
      has: [{ type: "header", key: "x-check-user", value: "1" }],
    },
  ],
};

export function proxy(request: any) {
  if (request.nextUrl.pathname.startsWith("/users/")) {
    return NextResponse.redirect(new URL("/verified-user", request.url));
  }
  request.cookies.set("session", "fresh-token");
  request.cookies.set({ name: "rotated", value: "yes" });
  request.cookies.delete("stale");
  request.headers.set("x-mw-forwarded", "ok");
  return NextResponse.next({ request });
}
`,
		"src/app/layout.tsx": `
export default function RootLayout({ children }: { children: any }) {
  return <html><body>{children}</body></html>;
}
`,
		"src/app/page.tsx": `
export default function Home() {
  return <h1>Home</h1>;
}
`,
		"src/app/api/session/check/route.ts": `
import { NextResponse } from "next/server";
import { cookies, headers } from "next/headers";

export async function GET(req: Request) {
  const jar = await cookies();
  const hdrs = await headers();
  return NextResponse.json({
    session: jar.get("session")?.value ?? null,
    rotated: jar.get("rotated")?.value ?? null,
    stale: jar.get("stale")?.value ?? null,
    theme: jar.get("theme")?.value ?? null,
    cookieHeader: req.headers.get("cookie") || "",
    forwarded: hdrs.get("x-mw-forwarded") || "",
  });
}
`,
	})

	if _, err := build.CompileWithOptions(build.CompileOptions{ProjectDir: proj, OutDir: outDir}); err != nil {
		t.Fatalf("compile failed: %v", err)
	}

	runner := startTestRunner(t, outDir)
	handler := newStaticHandler(filepath.Join(outDir, "static"), runner, loadConfigRules(outDir))

	// (b) Mutated request cookies + headers forwarded via NextResponse.next({ request }).
	{
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/api/session/check", nil)
		req.Header.Set("Cookie", "session=old-token; theme=dark; stale=remove-me")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		res := rec.Result()
		body, _ := io.ReadAll(res.Body)
		s := string(body)
		if res.StatusCode != 200 {
			t.Fatalf("expected 200, got %d body=%s", res.StatusCode, s)
		}
		for _, want := range []string{
			`"session":"fresh-token"`,
			`"rotated":"yes"`,
			`"stale":null`,
			`"theme":"dark"`,
			`"forwarded":"ok"`,
		} {
			if !strings.Contains(s, want) {
				t.Fatalf("expected response body to contain %s, got %s", want, s)
			}
		}
		if strings.Contains(s, "old-token") {
			t.Fatalf("expected old-token to be replaced by fresh-token, got %s", s)
		}
	}

	// Object matcher with `has` header condition.
	{
		reqSkip := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/users/42", nil)
		recSkip := httptest.NewRecorder()
		handler.ServeHTTP(recSkip, reqSkip)
		if recSkip.Code != 200 {
			t.Fatalf("expected object matcher without required header to skip middleware (200), got %d Location=%q", recSkip.Code, recSkip.Header().Get("Location"))
		}

		reqHit := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/users/42", nil)
		reqHit.Header.Set("x-check-user", "1")
		recHit := httptest.NewRecorder()
		handler.ServeHTTP(recHit, reqHit)
		if recHit.Code != 307 || !strings.HasSuffix(recHit.Header().Get("Location"), "/verified-user") {
			t.Fatalf("expected object matcher with required header to redirect 307 /verified-user, got %d Location=%q", recHit.Code, recHit.Header().Get("Location"))
		}
	}
}
