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
	"github.com/mayukh/native-next/internal/understand/router"
)

func TestPhase4AppRouterParity(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}

	proj := t.TempDir()
	outDir := filepath.Join(proj, "out")

	files := map[string]string{
		"package.json": `{"name":"phase4-test","private":true}`,
		"src/app/layout.tsx": `
export default function RootLayout({ children, sidebar }: any) {
  return <html><body><aside>{sidebar}</aside><main>{children}</main></body></html>;
}
`,
		"src/app/@sidebar/page.tsx": `
export default function SidebarHome() {
  return <nav>Home Sidebar</nav>;
}
`,
		"src/app/@sidebar/default.tsx": `
export default function SidebarDefault() {
  return <nav>Default Sidebar</nav>;
}
`,
		"src/app/forbidden.tsx": `
export default function Forbidden() {
  return <div>Custom 403 Forbidden</div>;
}
`,
		"src/app/unauthorized.tsx": `
export default function Unauthorized() {
  return <div>Custom 401 Unauthorized</div>;
}
`,
		"src/app/page.tsx": `
import { cacheLife, cacheTag, revalidateTag } from "next/cache";

let hits = 0;
async function getCachedCount(tag: string) {
  "use cache";
  cacheLife("minutes");
  cacheTag(tag);
  hits += 1;
  return hits;
}

export default async function HomePage({ searchParams }: any) {
  const sp = await searchParams;
  if (sp.bust === "1") {
    revalidateTag("counter");
  }
  const count = await getCachedCount("counter");
  return <section><h1>Home</h1><p data-hits={count}>hits:{count}</p></section>;
}
`,
		"src/app/(.)photo/[id]/page.tsx": `
export default function PhotoModal({ params }: any) {
  return <dialog>Modal {params?.id}</dialog>;
}
`,
		"src/app/photo/[id]/page.tsx": `
export default function PhotoFull({ params }: any) {
  return <article>Full {params?.id}</article>;
}
`,
		"src/app/blog/[slug]/page.tsx": `
export async function generateStaticParams() {
  return [{ slug: "hello-world" }];
}

export async function generateMetadata({ params }: any) {
  const { slug } = await params;
  return {
    title: "Post: " + slug,
    description: "Article about " + slug,
  };
}

export default async function BlogPost({ params }: any) {
  const { slug } = await params;
  return <article><h1>Blog {slug}</h1></article>;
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

	// Verify router.Scan picks up @slot, intercepting route, forbidden.tsx, unauthorized.tsx
	manifest, err := router.Scan(proj)
	if err != nil {
		t.Fatalf("router.Scan failed: %v", err)
	}
	if manifest.ForbiddenFile == "" || manifest.UnauthorizedFile == "" {
		t.Fatalf("expected ForbiddenFile and UnauthorizedFile to be scanned, got %q / %q", manifest.ForbiddenFile, manifest.UnauthorizedFile)
	}
	foundIntercept := false
	foundDefaultSlot := false
	for _, r := range manifest.Routes {
		if r.IsIntercept && r.URLPath == "/photo/[id]" {
			foundIntercept = true
		}
		if r.URLPath == "/blog/[slug]" && strings.HasSuffix(filepath.ToSlash(r.ParallelSlots["sidebar"]), "@sidebar/default.tsx") {
			foundDefaultSlot = true
		}
	}
	if !foundIntercept {
		t.Fatalf("expected intercepting route /photo/[id] in manifest: %+v", manifest.Routes)
	}
	if !foundDefaultSlot {
		t.Fatalf("expected /blog/[slug] to inherit @sidebar/default.tsx slot")
	}

	// Compile the app
	if _, err := build.CompileWithOptions(build.CompileOptions{ProjectDir: proj, OutDir: outDir}); err != nil {
		t.Fatalf("CompileWithOptions failed: %v", err)
	}

	// 4.4: Verify generateStaticParams pre-rendered static/blog/hello-world/index.html with generateMetadata!
	prerenderedPath := filepath.Join(outDir, "static", "blog", "hello-world", "index.html")
	preRaw, err := os.ReadFile(prerenderedPath)
	if err != nil {
		t.Fatalf("expected generateStaticParams to pre-render %s: %v", prerenderedPath, err)
	}
	preHTML := string(preRaw)
	if !strings.Contains(preHTML, "<title>Post: hello-world</title>") {
		t.Fatalf("expected generateMetadata title in pre-rendered HTML:\n%s", preHTML)
	}
	if !strings.Contains(preHTML, `<meta name="description" content="Article about hello-world">`) {
		t.Fatalf("expected generateMetadata description in pre-rendered HTML:\n%s", preHTML)
	}
	if !strings.Contains(preHTML, "<aside><nav>Default Sidebar</nav></aside>") {
		t.Fatalf("expected @sidebar/default.tsx rendered inside RootLayout:\n%s", preHTML)
	}

	// 4.3: Verify `"use cache"`, `cacheLife`, `cacheTag`, and `revalidateTag` on live Node worker
	runner, err := newFnRunner(outDir, "node")
	if err != nil {
		t.Fatalf("newFnRunner failed: %v", err)
	}
	t.Cleanup(func() {
		if runner.cmd != nil && runner.cmd.Process != nil {
			_ = runner.cmd.Process.Kill()
		}
	})

	route, params, ok := runner.match("/")
	if !ok {
		t.Fatalf("expected RSC route '/' to match")
	}

	fetchHome := func(urlStr string) string {
		req := httptest.NewRequest(http.MethodGet, urlStr, nil)
		rec := httptest.NewRecorder()
		runner.invoke(rec, req, route, params)
		b, _ := io.ReadAll(rec.Result().Body)
		return string(b)
	}

	first := fetchHome("http://127.0.0.1:3000/")
	second := fetchHome("http://127.0.0.1:3000/")
	if !strings.Contains(first, "hits:1") || !strings.Contains(second, "hits:1") {
		t.Fatalf("expected 'use cache' to return cached hits:1 on both requests:\nfirst=%s\nsecond=%s", first, second)
	}
	if !strings.Contains(first, "<aside><nav>Home Sidebar</nav></aside>") {
		t.Fatalf("expected @sidebar/page.tsx rendered on '/':\n%s", first)
	}
	busted := fetchHome("http://127.0.0.1:3000/?bust=1")
	if !strings.Contains(busted, "hits:2") {
		t.Fatalf("expected revalidateTag('counter') to invalidate cache and compute hits:2:\n%s", busted)
	}
}
