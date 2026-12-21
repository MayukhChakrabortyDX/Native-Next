package router

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanNext16Conventions(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		"src/middleware.ts",
		"src/app/layout.tsx",
		"src/app/template.tsx",
		"src/app/global-error.tsx",
		"src/app/not-found.tsx",
		"src/app/robots.txt",
		"src/app/page.tsx",
		"src/app/loading.tsx",
		"src/app/error.tsx",
		"src/app/@analytics/page.tsx",
		"src/app/@modal/default.tsx",
		"src/app/(marketing)/about/page.tsx",
		"src/app/blog/[slug]/page.tsx",
		"src/app/api/ping/route.ts",
	}
	for _, rel := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("export default function C(){}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	m, err := Scan(dir)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if m.MiddlewareFile == "" {
		t.Error("expected MiddlewareFile to be discovered")
	}
	if m.GlobalError == "" {
		t.Error("expected GlobalError to be discovered")
	}
	if len(m.MetadataFiles) != 1 {
		t.Errorf("expected 1 metadata file (robots.txt), got %d", len(m.MetadataFiles))
	}
	if len(m.APIRoutes) != 1 || m.APIRoutes[0].URLPath != "/api/ping" {
		t.Errorf("unexpected API routes: %+v", m.APIRoutes)
	}
	if len(m.Routes) != 3 {
		t.Fatalf("expected 3 page routes (/, /about, /blog/[slug]), got %d", len(m.Routes))
	}
	var root Route
	for _, r := range m.Routes {
		if r.URLPath == "/" {
			root = r
		}
	}
	if len(root.Templates) != 1 {
		t.Errorf("expected 1 template on root route, got %d", len(root.Templates))
	}
	if root.Loading == "" || root.ErrorFile == "" {
		t.Errorf("expected loading & error files on root route, got loading=%q error=%q", root.Loading, root.ErrorFile)
	}
	if len(root.ParallelSlots) != 2 {
		t.Errorf("expected 2 parallel slots (@analytics, @modal), got %v", root.ParallelSlots)
	}
}

func TestAPIRouteSpecificitySorting(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		"src/app/layout.tsx",
		"src/app/page.tsx",
		"src/app/api/users/[userId]/role-assignments/route.ts",
		"src/app/api/users/me/role-assignments/route.ts",
		"src/app/api/workloads/[provider]/route.ts",
		"src/app/api/workloads/summary/route.ts",
		"src/app/api/v1/[...path]/route.ts",
		"src/app/api/v1/events/route.ts",
	}
	for _, rel := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("export async function GET(){}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	m, err := Scan(dir)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	idx := map[string]int{}
	for i, ar := range m.APIRoutes {
		idx[ar.URLPath] = i
	}
	assertBefore := func(a, b string) {
		t.Helper()
		ia, oka := idx[a]
		ib, okb := idx[b]
		if !oka || !okb {
			t.Fatalf("missing routes in manifest: %q (%v), %q (%v)", a, oka, b, okb)
		}
		if ia >= ib {
			t.Errorf("expected %q (idx %d) before %q (idx %d); order=%+v", a, ia, b, ib, m.APIRoutes)
		}
	}
	assertBefore("/api/users/me/role-assignments", "/api/users/[userId]/role-assignments")
	assertBefore("/api/workloads/summary", "/api/workloads/[provider]")
	assertBefore("/api/v1/events", "/api/v1/[...path]")
}
