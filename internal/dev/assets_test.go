package dev

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mayukh/native-next/internal/build"
)

func TestEsbuildOffloadedFontsImagesAndDocAttrs(t *testing.T) {
	dir := t.TempDir()
	appDir := filepath.Join(dir, "src", "app")
	fontsDir := filepath.Join(dir, "src", "fonts")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(fontsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Dummy WOFF2 payloads (esbuild hashes & copies them verbatim via LoaderFile)
	if err := os.WriteFile(filepath.Join(fontsDir, "Sans-latin.woff2"), []byte("wOF2-sans-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fontsDir, "Serif-Regular.woff2"), []byte("wOF2-serif-regular"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fontsDir, "Serif-Bold.woff2"), []byte("wOF2-serif-bold"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Real 2x3 PNG so image.DecodeConfig extracts width=2, height=3
	img := image.NewRGBA(image.Rect(0, 0, 2, 3))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "brand.png"), pngBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"font-img-test","private":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "globals.css"), []byte(`body { font-family: var(--font-sans); }`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "layout.tsx"), []byte(`
import localFont from "next/font/local";
import "./globals.css";

const sans = localFont({
  src: "../fonts/Sans-latin.woff2",
  variable: "--font-sans",
  weight: "300 700",
  display: "swap",
  preload: true,
});

const serif = localFont({
  src: [
    { path: "../fonts/Serif-Regular.woff2", weight: "400", style: "normal" },
    { path: "../fonts/Serif-Bold.woff2", weight: "700", style: "normal" },
  ],
  variable: "--font-serif",
  display: "swap",
  preload: false,
  adjustFontFallback: "Times New Roman",
});

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="fr" className={`+"`${sans.variable} ${serif.variable} antialiased`"+`} suppressHydrationWarning data-theme="dark">
      <body className="min-h-screen">{children}</body>
    </html>
  );
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Async RSC page so RootLayout runs on the server and renders <html>/<body> + <Image>
	if err := os.WriteFile(filepath.Join(appDir, "page.tsx"), []byte(`
import Image from "next/image";
import ClientLogo from "./ClientLogo";

export default async function HomePage() {
  return (
    <main>
      <Image src="/hero.svg" alt="Hero" fill />
      <ClientLogo />
    </main>
  );
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(appDir, "ClientLogo.tsx"), []byte(`"use client";
import Image from "next/image";
import brand from "./brand.png";

export default function ClientLogo() {
  return <Image src={brand} alt="Brand" />;
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(dir, "out")
	if _, err := build.CompileWithOptions(build.CompileOptions{ProjectDir: dir, OutDir: outDir}); err != nil {
		t.Fatalf("compile failed: %v", err)
	}

	// 1. Verify esbuild emitted all 3 hashed .woff2 files + hashed brand.png into static/_nn/assets/
	assetsDir := filepath.Join(outDir, "static", "_nn", "assets")
	assetEntries, err := os.ReadDir(assetsDir)
	if err != nil {
		t.Fatalf("read static/_nn/assets: %v", err)
	}
	var hasSans, hasSerifReg, hasSerifBold, hasBrandPNG bool
	for _, e := range assetEntries {
		n := e.Name()
		switch {
		case strings.HasPrefix(n, "Sans-latin-") && strings.HasSuffix(n, ".woff2"):
			hasSans = true
		case strings.HasPrefix(n, "Serif-Regular-") && strings.HasSuffix(n, ".woff2"):
			hasSerifReg = true
		case strings.HasPrefix(n, "Serif-Bold-") && strings.HasSuffix(n, ".woff2"):
			hasSerifBold = true
		case strings.HasPrefix(n, "brand-") && strings.HasSuffix(n, ".png"):
			hasBrandPNG = true
		}
	}
	if !hasSans || !hasSerifReg || !hasSerifBold || !hasBrandPNG {
		t.Fatalf("expected esbuild hashed assets (sans=%v serifReg=%v serifBold=%v brandPng=%v)", hasSans, hasSerifReg, hasSerifBold, hasBrandPNG)
	}

	// 2. Verify entry-*.css has @font-face rules with rewritten /_nn/assets/ URLs and CSS variable classes
	nnEntries, err := os.ReadDir(filepath.Join(outDir, "static", "_nn"))
	if err != nil {
		t.Fatal(err)
	}
	var cssContent, jsContent string
	for _, e := range nnEntries {
		if e.IsDir() {
			continue
		}
		raw, _ := os.ReadFile(filepath.Join(outDir, "static", "_nn", e.Name()))
		if strings.HasSuffix(e.Name(), ".css") {
			cssContent += string(raw)
		} else if strings.HasSuffix(e.Name(), ".js") {
			jsContent += string(raw)
		}
	}
	for _, want := range []string{
		"@font-face",
		"__nn_font_font_sans",
		"__nn_var_font_sans",
		"--font-sans:",
		"__nn_font_font_serif",
		"__nn_var_font_serif",
		"--font-serif:",
		"/_nn/assets/Sans-latin-",
		"/_nn/assets/Serif-Regular-",
		"/_nn/assets/Serif-Bold-",
	} {
		if !strings.Contains(cssContent, want) {
			t.Errorf("entry CSS missing %q\nCSS:\n%s", want, cssContent)
		}
	}
	// Verify static image import decoded 2x3 PNG dimensions in bundled JS
	if !strings.Contains(jsContent, "width:2,height:3") && !strings.Contains(jsContent, "width: 2, height: 3") {
		t.Errorf("bundled JS missing decoded static image dimensions (width:2, height:3)")
	}

	// 3. Verify live RSC HTML shell emits <html lang="fr" class="__nn_var_font_sans __nn_var_font_serif antialiased" data-theme="dark">,
	//    <body class="min-h-screen">, preload link ONLY for Sans-latin, and fill-styled <img>.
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
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/", nil)
	runner.invoke(rec, req, route, params)
	if rec.Code != 200 {
		t.Fatalf("GET / expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	html := rec.Body.String()
	for _, want := range []string{
		`lang="fr"`,
		`class="__nn_var_font_sans __nn_var_font_serif antialiased"`,
		`data-theme="dark"`,
		`<body class="min-h-screen">`,
		`<link rel="preload" href="/_nn/assets/Sans-latin-`,
		`as="font" type="font/woff2" crossorigin="anonymous"`,
		`position:absolute;height:100%;width:100%;inset:0px;color:transparent;`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("RSC HTML missing %q\nHTML:\n%s", want, html)
		}
	}
	if strings.Contains(html, `<link rel="preload" href="/_nn/assets/Serif-`) {
		t.Errorf("preload:false font should NOT emit <link rel=\"preload\">\nHTML:\n%s", html)
	}
}
