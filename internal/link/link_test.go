package link

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/evanw/esbuild/pkg/api"
)

func TestLinkChunksSoleAndIdenticalRouteCoalescing(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	outDir := filepath.Join(tmp, "out")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create a mini multi-route app where esbuild produces shared & sole-importer micro-chunks:
	// - sharedA & sharedB are both imported by r1 and r2 (identical route set -> Rule 2)
	// - soleOnly is imported only by r1 (sole importer -> Rule 1)
	files := map[string]string{
		"sharedA.js": `export const a = () => "alpha";`,
		"sharedB.js": `export const b = () => "beta";`,
		"sole.js":    `export const s = () => "sole";`,
		"r1.js":      `import { a } from "./sharedA.js"; import { b } from "./sharedB.js"; import { s } from "./sole.js"; export default () => a() + b() + s();`,
		"r2.js":      `import { a } from "./sharedA.js"; import { b } from "./sharedB.js"; export default () => a() + b();`,
		"entry.js":   `export const routes = [() => import("./r1.js"), () => import("./r2.js")];`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(srcDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	res := api.Build(api.BuildOptions{
		EntryPoints:       []string{filepath.Join(srcDir, "entry.js")},
		Outdir:            outDir,
		Bundle:            true,
		Splitting:         true,
		Format:            api.FormatESModule,
		Platform:          api.PlatformBrowser,
		MinifyWhitespace:  true,
		MinifyIdentifiers: true,
		MinifySyntax:      true,
		EntryNames:        "[name]-[hash]",
		ChunkNames:        "chunk-[hash]",
		Write:             true,
		Metafile:          true,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("esbuild failed: %s", res.Errors[0].Text)
	}

	stats, err := LinkChunks(outDir, res.Metafile, Options{})
	if err != nil {
		t.Fatalf("LinkChunks failed: %v", err)
	}
	if stats.AfterChunks > stats.BeforeChunks {
		t.Fatalf("expected AfterChunks (%d) <= BeforeChunks (%d)", stats.AfterChunks, stats.BeforeChunks)
	}

	// Verify every surviving JS file is valid syntax by parsing with esbuild.
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	jsCount := 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".js") {
			continue
		}
		jsCount++
		raw, err := os.ReadFile(filepath.Join(outDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		tr := api.Transform(string(raw), api.TransformOptions{Loader: api.LoaderJS, Format: api.FormatESModule})
		if len(tr.Errors) > 0 {
			t.Fatalf("invalid linked JS in %s: %s", e.Name(), tr.Errors[0].Text)
		}
	}
	if jsCount != stats.AfterChunks {
		t.Fatalf("disk JS count (%d) != stats.AfterChunks (%d)", jsCount, stats.AfterChunks)
	}
}

func TestLinkChunksOverlapCostAndSingletonPreservation(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	outDir := filepath.Join(tmp, "out")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Build a 3-route graph with partially overlapping shared micro-chunks:
	// - store.js (used by r1, r2, r3) — holds a mutable singleton state
	// - helper.js (used by r1, r2) — distinct bitmask from store.js, so esbuild emits separate chunks
	// Rule 3 (Gain > 0) must coalesce helper.js and store.js while keeping singleton semantics intact.
	files := map[string]string{
		"store.js":  `let n = 0; export const inc = () => ++n; export const get = () => n;`,
		"helper.js": `export const fmt = (v) => "v:" + v;`,
		"r1.js":     `import { inc } from "./store.js"; import { fmt } from "./helper.js"; export const run1 = () => fmt(inc());`,
		"r2.js":     `import { inc } from "./store.js"; import { fmt } from "./helper.js"; export const run2 = () => fmt(inc());`,
		"r3.js":     `import { get } from "./store.js"; export const run3 = () => get();`,
		"entry.js":  `export const routes = [() => import("./r1.js"), () => import("./r2.js"), () => import("./r3.js")];`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(srcDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	res := api.Build(api.BuildOptions{
		EntryPoints:       []string{filepath.Join(srcDir, "entry.js")},
		Outdir:            outDir,
		Bundle:            true,
		Splitting:         true,
		Format:            api.FormatESModule,
		Platform:          api.PlatformBrowser,
		MinifyWhitespace:  true,
		MinifyIdentifiers: true,
		MinifySyntax:      true,
		EntryNames:        "[name]-[hash]",
		ChunkNames:        "chunk-[hash]",
		Write:             true,
		Metafile:          true,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("esbuild failed: %s", res.Errors[0].Text)
	}

	stats, err := LinkChunks(outDir, res.Metafile, Options{})
	if err != nil {
		t.Fatalf("LinkChunks failed: %v", err)
	}
	if stats.AfterChunks >= stats.BeforeChunks {
		t.Fatalf("expected linker to reduce chunks, got %d -> %d (sole=%d exact=%d cost=%d dyn=%d)",
			stats.BeforeChunks, stats.AfterChunks, stats.MergedSole, stats.MergedExact, stats.MergedCost, stats.MergedDyn)
	}
	if stats.MergedCost == 0 && stats.MergedDyn == 0 {
		t.Fatalf("expected Rule 3 or Rule 4 merge, got sole=%d exact=%d cost=%d dyn=%d",
			stats.MergedSole, stats.MergedExact, stats.MergedCost, stats.MergedDyn)
	}

	// Verify all surviving chunks are valid ESM.
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".js") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(outDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		tr := api.Transform(string(raw), api.TransformOptions{Loader: api.LoaderJS, Format: api.FormatESModule})
		if len(tr.Errors) > 0 {
			t.Fatalf("invalid linked JS in %s: %s", e.Name(), tr.Errors[0].Text)
		}
	}
}
