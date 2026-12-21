package dev

import (
	"encoding/json"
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

func TestRSCBoundarySplitStreamingAndSoftNav(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}

	proj := t.TempDir()
	outDir := filepath.Join(proj, "out")

	files := map[string]string{
		"package.json": `{"name":"rsc-test","private":true}`,
		"tsconfig.json": `{
  "compilerOptions": {
    "baseUrl": ".",
    "paths": { "@/*": ["src/*"] }
  }
}`,
		"src/lib/secret.server.ts": `
import "server-only";
export const SECRET_BANNER = "SUPER_SECRET_SERVER_TOKEN_999";
export async function loadSeed() {
  await new Promise((r) => setTimeout(r, 15));
  return { msg: "streamed-from-server", secret: SECRET_BANNER };
}
`,
		"src/components/ClientBox.tsx": `
"use client";
import { useState } from "react";
export function ClientBox({ label, seed, children }: any) {
  const [count, setCount] = useState(0);
  return <div onClick={() => setCount(count + 1)}>{label}:{count}{children}</div>;
}
`,
		"src/app/layout.tsx": `
export const metadata = { title: "RSC Parity App" };
export default function RootLayout({ children }: any) {
  return <html><body><main>{children}</main></body></html>;
}
`,
		"src/app/page.tsx": `
import { SECRET_BANNER, loadSeed } from "@/lib/secret.server";
import { ClientBox } from "@/components/ClientBox";

export default async function Page() {
  const seed = loadSeed();
  return (
    <section data-server={SECRET_BANNER}>
      <h1>Hello RSC</h1>
      <ClientBox label="Counter" seed={seed}>
        <span>Server child inside client island</span>
      </ClientBox>
    </section>
  );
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
		t.Fatalf("CompileWithOptions failed: %v", err)
	}

	// 2.1: Assert ZERO server-only secret leaked into any client JS chunk under static/_nn/
	nnDir := filepath.Join(outDir, "static", "_nn")
	entries, err := os.ReadDir(nnDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".js") {
			continue
		}
		raw, _ := os.ReadFile(filepath.Join(nnDir, e.Name()))
		if strings.Contains(string(raw), "SUPER_SECRET_SERVER_TOKEN_999") {
			t.Fatalf("server-only secret leaked into client bundle %s", e.Name())
		}
	}

	// Start persistent Node worker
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
		t.Fatalf("expected RSC route '/' to match in fnRunner")
	}

	// 2.2: Full SSR streaming HTML response with `<nn-island>` and streamed `<script>window.__nn.resolve(0,...)</script>`
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/", nil)
	rec := httptest.NewRecorder()
	runner.invoke(rec, req, route, params)
	res := rec.Result()
	bodyBytes, _ := io.ReadAll(res.Body)
	body := string(bodyBytes)

	if res.StatusCode != 200 {
		t.Fatalf("expected 200 for RSC SSR, got %d: %s", res.StatusCode, body)
	}
	if !strings.Contains(body, `data-server="SUPER_SECRET_SERVER_TOKEN_999"`) {
		t.Fatalf("expected server-rendered attribute in SSR HTML:\n%s", body)
	}
	if !strings.Contains(body, `<nn-island `) || !strings.Contains(body, `data-export="ClientBox"`) {
		t.Fatalf("expected <nn-island> placeholder for ClientBox in SSR HTML:\n%s", body)
	}
	if !strings.Contains(body, `$nnPromise`) {
		t.Fatalf("expected serialized $nnPromise reference in data-props:\n%s", body)
	}
	if !strings.Contains(body, `window.__nn.resolve(0,{"msg":"streamed-from-server","secret":"SUPER_SECRET_SERVER_TOKEN_999"})`) {
		t.Fatalf("expected streamed promise resolution script in SSR HTML:\n%s", body)
	}

	// 2.3: Soft navigation / router.refresh() JSON payload (`?__nn_data=1`)
	reqData := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/?__nn_data=1", nil)
	reqData.Header.Set("Accept", "application/vnd.nn+json")
	recData := httptest.NewRecorder()
	runner.invoke(recData, reqData, route, params)
	resData := recData.Result()
	dataBytes, _ := io.ReadAll(resData.Body)
	if resData.StatusCode != 200 {
		t.Fatalf("expected 200 for __nn_data=1, got %d: %s", resData.StatusCode, string(dataBytes))
	}
	var payload struct {
		HTML     string `json:"html"`
		Title    string `json:"title"`
		Promises map[string]struct {
			OK    bool           `json:"ok"`
			Value map[string]any `json:"value"`
		} `json:"promises"`
	}
	if err := json.Unmarshal(dataBytes, &payload); err != nil {
		t.Fatalf("failed to parse __nn_data JSON: %v\n%s", err, string(dataBytes))
	}
	if !strings.Contains(payload.HTML, "<h1>Hello RSC</h1>") {
		t.Fatalf("expected server HTML fragment in __nn_data payload, got: %s", payload.HTML)
	}
	if !payload.Promises["0"].OK || payload.Promises["0"].Value["msg"] != "streamed-from-server" {
		t.Fatalf("expected resolved promise 0 in __nn_data payload, got: %+v", payload.Promises)
	}
}
