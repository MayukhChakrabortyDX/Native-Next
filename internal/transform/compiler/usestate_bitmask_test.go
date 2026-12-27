package compiler

import (
	"strings"
	"testing"
)

func TestUseStateBitmaskReduction(t *testing.T) {
	t.Run("ZeroRuntimeFrameImports", func(t *testing.T) {
		src := `"use client";
import { useState } from "react";
export default function Counter() {
	const [count, setCount] = useState(0);
	return <button onClick={() => setCount(c => c + 1)}>Count: {count}</button>;
}
`
		res := CompileFile("Counter.tsx", src)
		for _, d := range res.Diagnostics {
			if d.Severity == SeverityError {
				t.Fatalf("unexpected error: %s\n%s", d.String(), res.Code)
			}
		}
		for _, forbidden := range []string{"$f(", "$g(", "$s(", "$w(", "$e(", "$d("} {
			if strings.Contains(res.Code, forbidden) {
				t.Errorf("expected zero %q in bitmask-reduced component:\n%s", forbidden, res.Code)
			}
		}
		for _, want := range []string{
			"import { $q } from \"@native-next/runtime\";",
			"document.createElement(\"button\")",
			"let _d: number = 0; let _fl!: () => void;",
			"let count: any = 0, _n$0: any = count;",
			"_n$0 = typeof _x === 'function' ? _x(_d & 1 ? _n$0 : count) : _x; if (!_d) $q(_fl); _d |= 1;",
			"if (Object.is(count, _n$0)) return;",
			".textContent = `Count: ${(count) ?? \"\"}`;",
			".__nnDispose = (): void => { _d = -1; };",
		} {
			if !strings.Contains(res.Code, want) {
				t.Errorf("expected %q in compiled output:\n%s", want, res.Code)
			}
		}
	})

	t.Run("LazyInitializerFunctionRef", func(t *testing.T) {
		src := `"use client";
import { useState } from "react";
function computeInitial() { return 99; }
export function LazyBox() {
	const [val, setVal] = useState(computeInitial);
	return <div onClick={() => setVal(1)}>{val}</div>;
}
`
		res := CompileFile("LazyBox.tsx", src)
		if !strings.Contains(res.Code, "typeof _iv === 'function' ? _iv() : _iv") {
			t.Fatalf("expected runtime lazy initializer check for function reference:\n%s", res.Code)
		}
	})

	t.Run("SingleAndElidedDestructuring", func(t *testing.T) {
		src := `"use client";
import { useState } from "react";
export function Edges() {
	const [onlyVal] = useState(7);
	const [, onlySet] = useState(0);
	return <button onClick={() => onlySet(1)}>{onlyVal}</button>;
}
`
		res := CompileFile("Edges.tsx", src)
		for _, d := range res.Diagnostics {
			if d.Severity == SeverityError {
				t.Fatalf("unexpected error: %s\n%s", d.String(), res.Code)
			}
		}
		if !strings.Contains(res.Code, "let onlyVal: any = 7, _n$0: any = onlyVal;") {
			t.Fatalf("expected 1-binding useState to compile cleanly:\n%s", res.Code)
		}
		if !strings.Contains(res.Code, "const onlySet:") {
			t.Fatalf("expected elided-value useState to compile cleanly:\n%s", res.Code)
		}
	})

	t.Run("DOMBeforeEffectOrderingInFlush", func(t *testing.T) {
		src := `"use client";
import { useState, useEffect } from "react";
export function Ordered() {
	const [n, setN] = useState(0);
	useEffect(() => {
		document.title = String(n);
		return () => { document.title = ""; };
	}, [n]);
	return <button onClick={() => setN(n + 1)}>{n}</button>;
}
`
		res := CompileFile("Ordered.tsx", src)
		flIdx := strings.Index(res.Code, "_fl = (): void => {")
		if flIdx < 0 {
			t.Fatalf("missing _fl:\n%s", res.Code)
		}
		flCode := res.Code[flIdx:]
		domIdx := strings.Index(flCode, ".textContent =")
		effIdx := strings.Index(flCode, "$qp(_fls)")
		if domIdx < 0 || effIdx < 0 || domIdx >= effIdx {
			t.Fatalf("expected Phase 2 DOM update before Phase 3 passive effect in _fl:\n%s", flCode)
		}
	})

	t.Run("PropBitmaskPushParentToChild", func(t *testing.T) {
		src := `"use client";
import { useState } from "react";
function Display({ label, active }: { label: string; active: boolean }) {
	return <span className={active ? "on" : "off"}>{label}</span>;
}
export default function Host() {
	const [label, setLabel] = useState("A");
	const [active, setActive] = useState(false);
	return (
		<div>
			<Display label={label} active={active} />
			<button onClick={() => { setLabel("B"); setActive(true); }}>Go</button>
		</div>
	);
}
`
		res := CompileFile("Host.tsx", src)
		for _, d := range res.Diagnostics {
			if d.Severity == SeverityError {
				t.Fatalf("unexpected error: %s\n%s", d.String(), res.Code)
			}
		}
		// active -> bit 1, label -> bit 2 (alphabetical sort)
		if !strings.Contains(res.Code, `(Display as any).$m = { active: 1, label: 2 };`) {
			t.Fatalf("expected static Display.$m prop bitmask map:\n%s", res.Code)
		}
		if !strings.Contains(res.Code, `.$u = (_m: number): void => {`) {
			t.Fatalf("expected Display root element $u push hook:\n%s", res.Code)
		}
		if !strings.Contains(res.Code, `_last.$u(_pm)`) {
			t.Fatalf("expected Host to push prop mask via _last.$u(_pm):\n%s", res.Code)
		}
	})

	t.Run("DerivedDynamicTagMemoInvocation", func(t *testing.T) {
		src := `"use client";
export function Button({ asChild = false, children }: any) {
	const Comp = asChild ? "a" : "button";
	return <Comp>{children}</Comp>;
}
`
		res := CompileFile("Button.tsx", src)
		if !strings.Contains(res.Code, "dynTag(Comp(),") {
			t.Fatalf("expected derived local tag Comp to be invoked as Comp() in dynTag:\n%s", res.Code)
		}
	})

	t.Run("UseEffectCleanupSnapshotAndBatchOrder", func(t *testing.T) {
		src := `"use client";
import { useState, useEffect } from "react";
export function Room({ userId }: { userId: string }) {
	const [room, setRoom] = useState("lobby");
	const [profile, setProfile] = useState({ id: 1 });
	useEffect(() => {
		console.log("no-cleanup", room);
	}, [room]);
	useEffect(() => {
		console.log("connect", room);
		return () => console.log("disconnect", room);
	}, [room]);
	useEffect(() => {
		console.log("uid", userId);
	}, [userId]);
	useEffect(() => {
		console.log("pid", profile.id);
	}, [profile.id]);
	return <button onClick={() => setRoom("vip")}>{room}</button>;
}
`
		res := CompileFile("Room.tsx", src)
		for _, d := range res.Diagnostics {
			if d.Severity == SeverityError {
				t.Fatalf("unexpected error: %s\n%s", d.String(), res.Code)
			}
		}
		for _, want := range []string{
			"const _s_room = (room);",
			`console.log("disconnect", _s_room)`,
			"const _fle = (): void => {",
			"(Room as any).$m = { userId: 1 };",
			"!Object.is(_ed$",
			"$qp(",
		} {
			if !strings.Contains(res.Code, want) {
				t.Errorf("expected %q in compiled useEffect output:\n%s", want, res.Code)
			}
		}
	})

	t.Run("StatelessUseEffectZeroFrame", func(t *testing.T) {
		src := `"use client";
import { useEffect } from "react";
export function Tracker({ page }: { page: string }) {
	useEffect(() => {
		console.log("track", page);
	}, [page]);
	return <span>{page}</span>;
}
`
		res := CompileFile("Tracker.tsx", src)
		for _, forbidden := range []string{"$f(", "$e(", "$d("} {
			if strings.Contains(res.Code, forbidden) {
				t.Errorf("expected zero %q in stateless useEffect component:\n%s", forbidden, res.Code)
			}
		}
		if !strings.Contains(res.Code, "(Tracker as any).$m = { page: 1 };") || !strings.Contains(res.Code, "$qp(_fle)") {
			t.Fatalf("expected prop-triggered passive effect via $m and $qp(_fle):\n%s", res.Code)
		}
	})

	t.Run("UseMemoPhase15CachedAndObjectIsShortCircuit", func(t *testing.T) {
		src := `"use client";
import { useState, useMemo, useEffect } from "react";
export function MemoChain({ factor }: { factor: number }) {
	const [age, setAge] = useState(20);
	const constant = useMemo(() => ({ version: 1 }), []);
	const isAdult = useMemo(() => age >= 18, [age]);
	const label = useMemo(() => {
		return isAdult ? "Adult:" + factor : "Minor:" + factor;
	}, [isAdult, factor]);
	useEffect(() => {
		console.log("adult:", isAdult);
	}, [isAdult]);
	return <button onClick={() => setAge(a => a + 1)}>{constant.version}:{label}</button>;
}
`
		res := CompileFile("MemoChain.tsx", src)
		for _, d := range res.Diagnostics {
			if d.Severity == SeverityError {
				t.Fatalf("unexpected error: %s\n%s", d.String(), res.Code)
			}
		}
		for _, want := range []string{
			"const constant: any = (({ version: 1 }));",
			"let isAdult: any = (age >= 18);",
			"let label: any = (() => {",
			"if (!Object.is(isAdult, _mv$0)) { isAdult = _mv$0; _c |= 2; }",
			"if (_c & 2) { const _mv$1 =",
			"if (!Object.is(label, _mv$1)) { label = _mv$1; _c |= 4; }",
			"(MemoChain as any).$m = { factor: 1 };",
			"if (_m & 4) _u$7();",
		} {
			if !strings.Contains(res.Code, want) {
				t.Errorf("expected %q in Phase 1.5 useMemo output:\n%s", want, res.Code)
			}
		}
	})

	t.Run("UseContextBitmaskBareAndDestructured", func(t *testing.T) {
		src := `"use client";
import { useContext, useEffect } from "react";
declare const ThemeCtx: any;
declare const AppCtx: any;
export function ContextConsumer() {
	const theme = useContext(ThemeCtx);
	const { mode, count } = useContext(AppCtx);
	useEffect(() => {
		console.log(theme, mode, count);
		return () => console.log("bye", theme);
	}, [theme, mode, count]);
	return <div>{theme}:{mode}:{count}</div>;
}
`
		res := CompileFile("ContextConsumer.tsx", src)
		for _, d := range res.Diagnostics {
			if d.Severity == SeverityError {
				t.Fatalf("unexpected error: %s\n%s", d.String(), res.Code)
			}
		}
		for _, want := range []string{
			"$cx(ThemeCtx,",
			"$cx(AppCtx,",
			"const _s_theme = (theme);",
			"let mode: any = (_ctx$1.mode);",
			"let count: any = (_ctx$1.count);",
			"if (!Object.is(mode, _mv$0))",
			"if (!Object.is(count, _mv$1))",
		} {
			if !strings.Contains(res.Code, want) {
				t.Errorf("expected %q in useContext bitmask output:\n%s", want, res.Code)
			}
		}
	})
}
