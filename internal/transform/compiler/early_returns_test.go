package compiler

import (
	"strings"
	"testing"
)

func TestEarlyConditionalReturnsPureAOT(t *testing.T) {
	src := `"use client";
import { useState } from "react";

export function GuardedCard({ mode }: { mode: string }) {
  const [clicks, setClicks] = useState(0);
  if (mode === "hidden") return null;
  if (mode === "loading") {
    return <div id="loading">Loading...</div>;
  }
  return <button onClick={() => setClicks((c) => c + 1)}>Ready:{clicks}</button>;
}
`
	res := CompileFile("GuardedCard.tsx", src)
	if !strings.Contains(res.Code, "(GuardedCard as any).__nnNative = true;") {
		t.Fatalf("expected GuardedCard with early returns to compile as Pure AOT, got:\n%s", res.Code)
	}
	if !strings.Contains(res.Code, "(GuardedCard as any).$m = { mode: 1 };") {
		t.Fatalf("expected GuardedCard to export prop mask for mode, got:\n%s", res.Code)
	}
}

func TestProvenUseContextPureAOT(t *testing.T) {
	src := `"use client";
import { createContext, use } from "react";

const ThemeCtx = createContext("light");

export function TopUseCtx() {
  const theme = use(ThemeCtx);
  return <span>{theme}</span>;
}

export function CondUseCtx({ enabled }: { enabled: boolean }) {
  const v = enabled ? use(ThemeCtx) : "off";
  return <span>{v}</span>;
}

export function UsePromiseStillCompat({ p }: { p: Promise<string> }) {
  const val = use(p);
  return <span>{val}</span>;
}
`
	res := CompileFile("UseCtx.tsx", src)
	if !strings.Contains(res.Code, "(TopUseCtx as any).__nnNative = true;") {
		t.Fatalf("expected TopUseCtx to compile as Pure AOT, got:\n%s", res.Code)
	}
	if !strings.Contains(res.Code, "(CondUseCtx as any).__nnNative = true;") {
		t.Fatalf("expected CondUseCtx to compile as Pure AOT, got:\n%s", res.Code)
	}
	if strings.Contains(res.Code, "(UsePromiseStillCompat as any).__nnNative = true;") {
		t.Fatalf("expected UsePromiseStillCompat to stay in Compat (NOT Pure AOT), got:\n%s", res.Code)
	}
}
