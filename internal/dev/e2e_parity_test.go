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

func TestStrictTypePromotionFailsBuildOnTS2304(t *testing.T) {
	proj := t.TempDir()
	outDir := filepath.Join(proj, "out")
	files := map[string]string{
		"package.json": `{"name":"ts-err-test","private":true}`,
		"src/app/layout.tsx": `
export default function RootLayout({ children }: { children: any }) {
  return <html><body>{children}</body></html>;
}
`,
		"src/app/page.tsx": `
export default function Page() {
  return <div>{undeclaredSymbolThatMustFail}</div>;
}
`,
	}
	for rel, content := range files {
		full := filepath.Join(proj, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	_, err := build.CompileWithOptions(build.CompileOptions{ProjectDir: proj, OutDir: outDir})
	if err == nil {
		t.Fatalf("expected CompileWithOptions to fail on TS2304 undefined identifier, but it succeeded")
	}
	if !strings.Contains(err.Error(), "TS2304") {
		t.Fatalf("expected TS2304 error, got: %v", err)
	}
}

func TestE2EFullParitySuite(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}

	// 1. Verify examples/stress-app compiles with ZERO strict TypeScript warnings/errors.
	stressDir := filepath.Join("..", "..", "examples", "stress-app")
	stressOut := filepath.Join(t.TempDir(), "stress-out")
	stats, err := build.CompileWithOptions(build.CompileOptions{ProjectDir: stressDir, OutDir: stressOut})
	if err != nil {
		t.Fatalf("stress-app compile failed: %v", err)
	}
	for _, d := range stats.Diagnostics {
		if strings.HasPrefix(d.Code, "TS") {
			t.Fatalf("expected 0 strict TypeScript diagnostics on stress-app, got: %s", d.String())
		}
	}

	// 2. Full runtime parity app: middleware 307 redirect, dynamic [...path] API,
	//    multi-Set-Cookie via zero-arg cookies(), and live SSE ReadableStream.
	proj := t.TempDir()
	outDir := filepath.Join(proj, "out")
	files := map[string]string{
		"package.json": `{"name":"e2e-parity","private":true}`,
		"src/proxy.ts": `
import { NextResponse } from "next/server";
export function proxy(request: any) {
  const { pathname } = request.nextUrl;
  if (pathname === "/private") {
    return NextResponse.redirect(new URL("/login", request.url));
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
  return <h1>E2E Home</h1>;
}
`,
		"src/app/login/page.tsx": `
export default function Login() {
  return <h1>Login Page</h1>;
}
`,
		"src/app/api/v1/[...path]/route.ts": `
import { NextResponse } from "next/server";
import { cookies } from "next/headers";
export async function GET(_req: Request, ctx: { params: Promise<{ path: string[] }> }) {
  const { path } = await ctx.params;
  const jar = await cookies();
  jar.set("c1", "v1", { httpOnly: true, path: "/" });
  jar.set("c2", "v2", { path: "/" });
  return NextResponse.json({ segments: path, incoming: jar.get("session")?.value || null });
}
`,
		"src/app/api/events/route.ts": `
export async function GET() {
  const encoder = new TextEncoder();
  const stream = new ReadableStream({
    start(controller) {
      controller.enqueue(encoder.encode("data: ping1\n\n"));
      controller.enqueue(encoder.encode("data: ping2\n\n"));
      controller.close();
    },
  });
  return new Response(stream, {
    headers: { "content-type": "text/event-stream", "cache-control": "no-cache" },
  });
}
`,
	}
	for rel, content := range files {
		full := filepath.Join(proj, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := build.CompileWithOptions(build.CompileOptions{ProjectDir: proj, OutDir: outDir}); err != nil {
		t.Fatalf("E2E parity app compile failed: %v", err)
	}

	runner, err := newFnRunner(outDir, "node")
	if err != nil {
		t.Fatalf("newFnRunner failed: %v", err)
	}
	t.Cleanup(func() {
		if runner.cmd != nil && runner.cmd.Process != nil {
			_ = runner.cmd.Process.Kill()
		}
	})

	// 2a. Middleware 307 redirect on /private
	mwReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/private", nil)
	mwRec := httptest.NewRecorder()
	if !runner.runMiddleware(mwRec, mwReq) {
		t.Fatalf("expected middleware to intercept /private with 307 redirect")
	}
	if mwRec.Code != 307 || !strings.HasSuffix(mwRec.Header().Get("Location"), "/login") {
		t.Fatalf("expected 307 -> /login, got %d Location=%q", mwRec.Code, mwRec.Header().Get("Location"))
	}

	// 2b. Dynamic catch-all API + zero-arg cookies() + multi-value Set-Cookie
	apiRoute, apiParams, ok := runner.match("/api/v1/costs/monthly")
	if !ok {
		t.Fatalf("expected /api/v1/costs/monthly to match catch-all route")
	}
	apiReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/api/v1/costs/monthly", nil)
	apiReq.Header.Set("Cookie", "session=abc123")
	apiRec := httptest.NewRecorder()
	runner.invoke(apiRec, apiReq, apiRoute, apiParams)
	apiRes := apiRec.Result()
	apiBody, _ := io.ReadAll(apiRes.Body)
	if apiRes.StatusCode != 200 || !strings.Contains(string(apiBody), `"segments":["costs","monthly"]`) || !strings.Contains(string(apiBody), `"incoming":"abc123"`) {
		t.Fatalf("unexpected catch-all API response (%d): %s", apiRes.StatusCode, string(apiBody))
	}
	if gotCookies := apiRes.Header.Values("Set-Cookie"); len(gotCookies) < 2 {
		t.Fatalf("expected >= 2 Set-Cookie headers, got: %v", gotCookies)
	}

	// 2c. Live SSE streaming endpoint
	sseRoute, sseParams, ok := runner.match("/api/events")
	if !ok {
		t.Fatalf("expected /api/events to match")
	}
	sseReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/api/events", nil)
	sseRec := httptest.NewRecorder()
	runner.invoke(sseRec, sseReq, sseRoute, sseParams)
	sseRes := sseRec.Result()
	sseBody, _ := io.ReadAll(sseRes.Body)
	if sseRes.StatusCode != 200 || !strings.Contains(sseRes.Header.Get("Content-Type"), "text/event-stream") || !strings.Contains(string(sseBody), "data: ping2") {
		t.Fatalf("unexpected SSE response (%d, %q): %s", sseRes.StatusCode, sseRes.Header.Get("Content-Type"), string(sseBody))
	}
}
