package compiler

import (
	"strings"
	"testing"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

func TestInlineCustomHooksPureAOT(t *testing.T) {
	src := `"use client";
import { useState, useCallback, useMemo } from "react";

function useToggle(initial = false) {
  const [on, setOn] = useState(initial);
  const toggle = useCallback(() => setOn((v) => !v), []);
  return [on, toggle] as const;
}

function useCounter(start = 0, step = 1) {
  const [count, setCount] = useState(start);
  const doubled = useMemo(() => count * 2, [count]);
  const inc = useCallback(() => setCount((c) => c + step), [step]);
  return { count, doubled, inc };
}

export function Panel({ step }: { step: number }) {
  const [a, toggleA] = useToggle(false);
  const [b, toggleB] = useToggle(true);
  const { count, doubled, inc } = useCounter(10, step);
  return (
    <div>
      <button onClick={toggleA}>{a ? "A1" : "A0"}</button>
      <button onClick={toggleB}>{b ? "B1" : "B0"}</button>
      <button onClick={inc}>{count}:{doubled}</button>
    </div>
  );
}
`
	res := CompileFile("Panel.tsx", src)
	panelIdx := strings.Index(res.Code, "export function Panel(")
	if panelIdx < 0 {
		t.Fatalf("missing Panel in output:\n%s", res.Code)
	}
	panelCode := res.Code[panelIdx:]
	if strings.Contains(panelCode, "useToggle(") || strings.Contains(panelCode, "useCounter(") {
		t.Fatalf("expected custom hook calls to be inlined into Panel, got:\n%s", panelCode)
	}
	if !strings.Contains(panelCode, "(Panel as any).__nnNative = true;") {
		t.Fatalf("expected Panel to compile as Pure AOT (__nnNative = true), got:\n%s", panelCode)
	}
	if res.Signals < 3 {
		t.Fatalf("expected >= 3 fused Bitmask AOT signals in Panel, got %d", res.Signals)
	}
}

func TestInlineComposableCustomHooks(t *testing.T) {
	src := `"use client";
import { useState, useEffect, useCallback } from "react";

function useBase(init = 0) {
  const [n, setN] = useState(init);
  return [n, setN] as const;
}

function useDoubleCounter(init = 0) {
  const [n, setN] = useBase(init);
  const inc2 = useCallback(() => setN((v: number) => v + 2), []);
  return { n, inc2 };
}

function useLogger(val: number) {
  useEffect(() => {
    (window as any).__log = val;
  }, [val]);
}

export function ComposedWidget() {
  const { n, inc2 } = useDoubleCounter(4);
  useLogger(n);
  return <button onClick={inc2}>{n}</button>;
}
`
	res := CompileFile("ComposedWidget.tsx", src)
	idx := strings.Index(res.Code, "export function ComposedWidget(")
	if idx < 0 {
		t.Fatalf("missing ComposedWidget in output:\n%s", res.Code)
	}
	wCode := res.Code[idx:]
	if strings.Contains(wCode, "useDoubleCounter(") || strings.Contains(wCode, "useBase(") || strings.Contains(wCode, "useLogger(") {
		t.Fatalf("expected all composed custom hooks to inline into ComposedWidget, got:\n%s", wCode)
	}
	if !strings.Contains(wCode, "(ComposedWidget as any).__nnNative = true;") {
		t.Fatalf("expected ComposedWidget to compile as Pure AOT, got:\n%s", wCode)
	}
}

func TestInlineCrossFileCustomHookPureAOT(t *testing.T) {
	hookFile := `import { useState, useCallback } from "react";
export function useRemoteToggle(init = false) {
  const [on, setOn] = useState(init);
  const flip = useCallback(() => setOn((v) => !v), []);
  return [on, flip] as const;
}
`
	sf := tsshim.ParseFile("useRemoteToggle.ts", hookFile)
	extDefs := tsshim.ExtractCustomHookDefs(sf, hookFile)

	compFile := `"use client";
import { useRemoteToggle } from "./useRemoteToggle";

export function RemoteToggleBtn() {
  const [on, flip] = useRemoteToggle(false);
  return <button onClick={flip}>{on ? "ON" : "OFF"}</button>;
}
`
	res := CompileFileWithHooks("RemoteToggleBtn.tsx", compFile, extDefs)
	idx := strings.Index(res.Code, "export function RemoteToggleBtn(")
	if idx < 0 {
		t.Fatalf("missing RemoteToggleBtn:\n%s", res.Code)
	}
	code := res.Code[idx:]
	if strings.Contains(code, "useRemoteToggle(") {
		t.Fatalf("expected cross-file custom hook to inline, got:\n%s", code)
	}
	if !strings.Contains(code, "(RemoteToggleBtn as any).__nnNative = true;") {
		t.Fatalf("expected RemoteToggleBtn to compile as Pure AOT, got:\n%s", code)
	}
}
