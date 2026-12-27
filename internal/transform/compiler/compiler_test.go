package compiler

import (
	"os"
	"strings"
	"testing"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

func TestCompileFixtureFiles(t *testing.T) {
	files := []string{
		"../../../examples/basic-app/src/app/layout.tsx",
		"../../../examples/basic-app/src/app/page.tsx",
		"../../../examples/basic-app/src/app/components/Counter.tsx",
		"../../../examples/basic-app/src/app/components/TodoList.tsx",
		"../../../examples/basic-app/src/app/about/page.tsx",
		"../../../examples/basic-app/src/app/blog/[slug]/page.tsx",
		"../../../examples/basic-app/src/app/not-found.tsx",
	}

	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		res := CompileFile(f, string(raw))
		if len(res.Diagnostics) > 0 {
			for _, d := range res.Diagnostics {
				t.Logf("%s diag: %s", f, d.String())
			}
		}
		if strings.Contains(res.Code, `from "react"`) {
			t.Errorf("%s still imports react:\n%s", f, res.Code)
		}
		// Ensure no uncompiled JSX remains outside hoisted template strings
		for _, line := range strings.Split(res.Code, "\n") {
			if strings.Contains(line, ".innerHTML =") || strings.Contains(line, "= template(") {
				continue
			}
			if strings.Contains(line, "</") {
				t.Errorf("%s still contains raw JSX outside template:\n%s", f, line)
			}
		}
		if strings.Contains(f, "src/app/page.tsx") && !strings.Contains(res.Code, "<li>Compile-time static loop unrolling</li>") {
			t.Errorf("%s did not unroll static features.map() into template HTML:\n%s", f, res.Code)
		}
		if strings.Contains(f, "Counter.tsx") && !strings.Contains(res.Code, ".$$click =") {
			t.Errorf("%s did not use single-handler event delegation (.$$click):\n%s", f, res.Code)
		}
		if strings.Contains(f, "TodoList.tsx") && !strings.Contains(res.Code, ".__nnDispose") {
			t.Errorf("%s did not emit synchronous unmount disposal (.__nnDispose):\n%s", f, res.Code)
		}
		if strings.Contains(f, "TodoList.tsx") && !strings.Contains(res.Code, "_fl = (): void => {") {
			t.Errorf("%s did not emit compile-time bitmask flush (_fl):\n%s", f, res.Code)
		}
		t.Logf("=== %s (templates=%d signals=%d) ===", f, res.Templates, res.Signals)
	}
}

func TestNoLeftoverJSXFallback(t *testing.T) {
	src := `
function renderBadge(label: string) {
	return <span className="badge">{label}</span>;
}

const ArrowComp = ({ ok }: { ok: boolean }) => (
	<div className="wrap">{ok ? <span className="ok">Yes</span> : <span className="no">No</span>}</div>
);

const staticBanner = <header>Hello</header>;

export default function Layout({ children }: { children: any }) {
	const icon = <svg><path d="M0 0" /></svg>;
	return (
		<main>
			{staticBanner}
			{icon}
			{renderBadge("Beta")}
			<ArrowComp ok={true} />
			{children}
		</main>
	);
}
`
	res := CompileFile("src/app/(dashboard)/layout.tsx", src)
	sf := tsshim.Parse("out.jsx", res.Code, tsshim.ScriptKindJSX)
	var leftover []string
	tsshim.ForEachNode(sf.AsNode(), func(n *tsshim.Node) bool {
		switch n.Kind {
		case tsshim.KindJsxElement, tsshim.KindJsxSelfClosingElement, tsshim.KindJsxFragment:
			leftover = append(leftover, tsshim.NodeText(sf, n))
			return false
		}
		return true
	})
	if len(leftover) > 0 {
		t.Fatalf("found %d leftover JSX nodes after CompileFile:\n%s\n\nFull output:\n%s",
			len(leftover), strings.Join(leftover, "\n---\n"), res.Code)
	}
}

func TestRewritePreservesJSXAttrNames(t *testing.T) {
	src := `
export function AlertChannels({ data }: { data: any }) {
	const [adding, setAdding] = useState(false);
	let body: any = null;
	if (data) {
		body = (
			<div>
				{adding ? (
					<NewChannel data={data} onDone={() => setAdding(false)} />
				) : (
					<button onClick={() => setAdding(true)}>Add</button>
				)}
			</div>
		);
	}
	return <section>{body}</section>;
}
`
	res := CompileFile("AlertChannels.tsx", src)
	if strings.Contains(res.Code, "props: true") || strings.Contains(res.Code, `".data="`) {
		t.Fatalf("JSX attribute name 'data' was corrupted into props.data:\n%s", res.Code)
	}
	sf := tsshim.Parse("out.jsx", res.Code, tsshim.ScriptKindJSX)
	var leftover []string
	tsshim.ForEachNode(sf.AsNode(), func(n *tsshim.Node) bool {
		switch n.Kind {
		case tsshim.KindJsxElement, tsshim.KindJsxSelfClosingElement, tsshim.KindJsxFragment:
			leftover = append(leftover, tsshim.NodeText(sf, n))
			return false
		}
		return true
	})
	if len(leftover) > 0 {
		t.Fatalf("found %d leftover JSX nodes:\n%s", len(leftover), strings.Join(leftover, "\n---\n"))
	}
}

func TestSyntheticPropsParamNoCollision(t *testing.T) {
	src := `
export function SavedCanvas({ view }: { view: any }) {
	const props = { initialUi: view.ui, isSnapshot: true };
	return <div {...props}>{view.name}</div>;
}
`
	res := CompileFile("SavedViewScreen.tsx", src)
	if strings.Contains(res.Code, "function SavedCanvas(props,") {
		t.Fatalf("synthetic parameter collided with user 'const props':\n%s", res.Code)
	}
	if !strings.Contains(res.Code, "function SavedCanvas($p: Record<string, any> = {}, $h?: Element | null)") {
		t.Fatalf("expected strict typed $p parameter:\n%s", res.Code)
	}
}

func TestCustomHookPreservesReactImport(t *testing.T) {
	src := `
import { useContext, useState } from "react";
export function useAuth(ctx: any) {
	const [ready] = useState(false);
	return { user: useContext(ctx), ready };
}
`
	res := CompileFile("useAuth.ts", src)
	if !strings.Contains(res.Code, `from "@native-next/react-compat"`) || !strings.Contains(res.Code, "useContext") || !strings.Contains(res.Code, "useState") {
		t.Fatalf("expected still-referenced React hooks to be forwarded to react-compat:\n%s", res.Code)
	}
}

func TestDynamicNodeSlotAndUnrollSiblingIndex(t *testing.T) {
	src := `
const items = ["a", "b", "c"];
export function Panel({ title }: { title: string }) {
	const body = <p>inner</p>;
	return (
		<section>
			{items.map((x) => <li>{x}</li>)}
			<div className="after">{body}{title}</div>
		</section>
	);
}
`
	res := CompileFile("Panel.tsx", src)
	// After 3 unrolled <li> nodes, the <div> must walk past all 3 siblings (index 3), NOT firstChild alone!
	if !strings.Contains(res.Code, ".firstChild.nextSibling.nextSibling.nextSibling;") && !strings.Contains(res.Code, ".childNodes[3]") {
		t.Fatalf("expected sibling after 3 unrolled items to walk to index 3:\n%s", res.Code)
	}
	// `{body}` must mount via `toNodes(...)` so DOM elements and nested Fragments don't stringify to "[object ...]".
	if !strings.Contains(res.Code, "toNodes(_v$") {
		t.Fatalf("expected dynamic child slot to mount DOM Nodes via toNodes:\n%s", res.Code)
	}
}

func TestLazyChildrenGetter(t *testing.T) {
	src := `
export function Shell() {
	return (
		<SidebarProvider>
			<Sidebar />
		</SidebarProvider>
	);
}
`
	res := CompileFile("Shell.tsx", src)
	if !strings.Contains(res.Code, "$$nn: true") || !strings.Contains(res.Code, "__nnRender()") {
		t.Fatalf("expected lazy $$nn children descriptor so Providers run before children:\n%s", res.Code)
	}
}

func TestNonReactiveCallPropNotGetter(t *testing.T) {
	src := `
export function DashboardLayout({ children }: { children: any }) {
	return (
		<Suspense fallback={<div />}>
			<TenantProvider seed={readTenantSeed()}>
				{children}
			</TenantProvider>
		</Suspense>
	);
}
`
	res := CompileFile("layout.tsx", src)
	if strings.Contains(res.Code, "get seed()") {
		t.Fatalf("non-reactive function call prop must NOT become a getter (would recreate Promise on Suspense retry):\n%s", res.Code)
	}
	if !strings.Contains(res.Code, "seed: readTenantSeed()") {
		t.Fatalf("expected plain prop assignment seed: readTenantSeed():\n%s", res.Code)
	}
}

func TestRestDestructuredProps(t *testing.T) {
	src := `
export function ActionBtn({ disabled = false, children, ...button }: any) {
	return <Btn disabled={disabled} {...button}>{children}</Btn>;
}
`
	res := CompileFile("ActionBtn.tsx", src)
	if !strings.Contains(res.Code, "const button: Record<string, any> = {};") {
		t.Fatalf("expected ...button rest parameter to be emitted:\n%s", res.Code)
	}
	if !strings.Contains(res.Code, `_k !== "disabled"`) || !strings.Contains(res.Code, `_k !== "children"`) {
		t.Fatalf("expected destructured keys to be excluded from ...button:\n%s", res.Code)
	}
}

func TestStrictTypeCheckOnCompiledOutput(t *testing.T) {
	dir := t.TempDir()
	// 1. Valid compiled component must pass strict TypeScript (noImplicitAny + strictNullChecks) with 0 errors.
	validSrc := `
import { useState } from "react";
export function Counter({ label = "Hits" }: { label?: string }) {
	const [count, setCount] = useState(0);
	return <button onClick={() => setCount(count + 1)}>{label}: {count}</button>;
}
`
	res := CompileFile("Counter.tsx", validSrc)
	validPath := dir + "/Counter.ts"
	if err := os.WriteFile(validPath, []byte(res.Code), 0o644); err != nil {
		t.Fatal(err)
	}
	if diags := tsshim.TypeCheckStrict(dir, []string{validPath}); len(diags) > 0 {
		t.Fatalf("expected 0 strict TypeScript diagnostics on compiled Counter.ts, got %d:\n%+v\n\nCode:\n%s", len(diags), diags, res.Code)
	}

	// 2. Broken output with an undefined identifier must be caught with TS2304.
	brokenPath := dir + "/Broken.ts"
	if err := os.WriteFile(brokenPath, []byte("export function Bad() { return missingIdent + 1; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	diags := tsshim.TypeCheckStrict(dir, []string{brokenPath})
	found2304 := false
	for _, d := range diags {
		if d.Code == 2304 {
			found2304 = true
			break
		}
	}
	if !found2304 {
		t.Fatalf("expected TS2304 diagnostic for undefined identifier, got: %+v", diags)
	}
}

func TestPhase3React19AOTParity(t *testing.T) {
	// 3.1: Lazy useState(() => init)
	t.Run("LazyUseState", func(t *testing.T) {
		src := `
import { useState } from "react";
export function Counter() {
	const [n, setN] = useState(() => 40 + 2);
	return <button onClick={() => setN(n + 1)}>{n}</button>;
}
`
		res := CompileFile("Counter.tsx", src)
		if !strings.Contains(res.Code, "let n: any = (() => 40 + 2)()") {
			t.Fatalf("expected lazy useState initializer to be invoked once:\n%s", res.Code)
		}
	})

	// 3.2: useEffect dependency array semantics ([] runs once, [a] subscribes only to a)
	t.Run("UseEffectDeps", func(t *testing.T) {
		src := `
import { useState, useEffect } from "react";
export function Watcher() {
	const [a, setA] = useState(0);
	const [b, setB] = useState(0);
	useEffect(() => {
		console.log(a);
		return () => console.log("bye");
	}, []);
	useEffect(() => {
		console.log(a, b);
	}, [a]);
	return <div>{a}{b}</div>;
}
`
		res := CompileFile("Watcher.tsx", src)
		if !strings.Contains(res.Code, "if (_cm & 1) _ef$") {
			t.Fatalf("expected useEffect([a]) to subscribe ONLY to state bit 1:\n%s", res.Code)
		}
		if strings.Contains(res.Code, "if (_cm & 3) _ef$") || strings.Contains(res.Code, "if (_cm & 2) _ef$") {
			t.Fatalf("expected b (bit 2) NOT to be subscribed when omitted from deps:\n%s", res.Code)
		}
		foundWarn := false
		for _, d := range res.Diagnostics {
			if d.Code == "NN-W001" {
				foundWarn = true
				break
			}
		}
		if !foundWarn {
			t.Fatalf("expected NN-W001 warning for signal read inside useEffect not in deps")
		}
	})

	// 3.3: Renamed destructured props + ...rest exclusion of external prop key
	t.Run("RenamedDestructuredProps", func(t *testing.T) {
		src := `
export function Badge({ className: cls = "btn", ...rest }: any) {
	return <span className={cls} {...rest}>ok</span>;
}
`
		res := CompileFile("Badge.tsx", src)
		if !strings.Contains(res.Code, `$p.className ?? "btn"`) {
			t.Fatalf("expected renamed prop cls to read $p.className ?? \"btn\":\n%s", res.Code)
		}
		if !strings.Contains(res.Code, `_k !== "className"`) {
			t.Fatalf("expected ...rest to exclude external key \"className\":\n%s", res.Code)
		}
	})

	// 3.4: Top-level const PascalCase = (...) => { ... } arrow component
	t.Run("ConstArrowComponent", func(t *testing.T) {
		src := `
import { useState } from "react";
export const Card = ({ title = "Hi" }: any) => {
	const [open, setOpen] = useState(false);
	return <div onClick={() => setOpen(!open)}>{title}: {open ? "on" : "off"}</div>;
};
`
		res := CompileFile("Card.tsx", src)
		if !strings.Contains(res.Code, "export const Card = ($p: Record<string, any> = {}, $h?: Element | null) =>") {
			t.Fatalf("expected const arrow component to be lowered with $p and $h:\n%s", res.Code)
		}
		if res.Signals != 1 || res.Templates < 1 {
			t.Fatalf("expected 1 signal and >=1 template for const arrow component, got signals=%d templates=%d\n%s", res.Signals, res.Templates, res.Code)
		}
		if strings.Contains(res.Code, "@native-next/react-compat") {
			t.Fatalf("expected zero-runtime output without react-compat import:\n%s", res.Code)
		}
	})

	// 3.5: onChange maps to native "change" on checkbox/radio/file/select, and "input" on text inputs
	t.Run("OnChangeMapping", func(t *testing.T) {
		src := `
export function FormControls({ onCheck, onPick, onType }: any) {
	return (
		<div>
			<input type="checkbox" onChange={onCheck} />
			<select onChange={onPick}><option value="a">A</option></select>
			<input type="text" onChange={onType} />
		</div>
	);
}
`
		res := CompileFile("FormControls.tsx", src)
		if strings.Count(res.Code, ".$$change = ") != 2 {
			t.Fatalf("expected 2 .$$change bindings (checkbox + select):\n%s", res.Code)
		}
		if strings.Count(res.Code, ".$$input = ") != 1 {
			t.Fatalf("expected 1 .$$input binding (text input):\n%s", res.Code)
		}
	})
}

func TestNextInternalTypeOnlyImports(t *testing.T) {
	hasW010 := func(diags []Diagnostic) bool {
		for _, d := range diags {
			if d.Code == "NN-W010" {
				return true
			}
		}
		return false
	}

	t.Run("AppRouterInstanceTypeOnly", func(t *testing.T) {
		src := `
import { AppRouterInstance } from "next/dist/shared/lib/app-router-context.shared-runtime";
export function navigateHome(router: AppRouterInstance) {
	router.push("/");
}
`
		res := CompileFile("nav.ts", src)
		if hasW010(res.Diagnostics) {
			t.Fatalf("expected zero NN-W010 warnings for type-only AppRouterInstance import, got: %+v", res.Diagnostics)
		}
		for _, d := range res.Diagnostics {
			if d.Severity == "error" {
				t.Fatalf("unexpected error diagnostic: %s\nCode:\n%s", d.String(), res.Code)
			}
		}
		if !strings.Contains(res.Code, `import type { AppRouterInstance } from "next/dist/shared/lib/app-router-context.shared-runtime";`) {
			t.Fatalf("expected type-only import rewrite:\n%s", res.Code)
		}

		// Verify strict TypeScript checking succeeds with the ambient declaration.
		dir := t.TempDir()
		ambient := `declare module "next/dist/shared/lib/app-router-context.shared-runtime" { export type AppRouterInstance = any; }` + "\n"
		if err := os.WriteFile(dir+"/ambient.d.ts", []byte(ambient), 0o644); err != nil {
			t.Fatal(err)
		}
		outPath := dir + "/nav.ts"
		if err := os.WriteFile(outPath, []byte(res.Code), 0o644); err != nil {
			t.Fatal(err)
		}
		if diags := tsshim.TypeCheckStrict(dir, []string{dir + "/ambient.d.ts", outPath}); len(diags) > 0 {
			t.Fatalf("expected 0 strict TypeScript diagnostics, got: %+v\nCode:\n%s", diags, res.Code)
		}
	})

	t.Run("ExplicitTypeAndInlineTypeImports", func(t *testing.T) {
		src := `
import type { Foo } from "next/dist/shared/lib/foo";
import { type Bar } from "next/dist/shared/lib/bar";
export function useBoth(a: Foo, b: Bar): Foo { return a; }
`
		res := CompileFile("types.ts", src)
		if hasW010(res.Diagnostics) {
			t.Fatalf("expected zero NN-W010 warnings for explicit type imports, got: %+v", res.Diagnostics)
		}
		for _, d := range res.Diagnostics {
			if d.Severity == "error" {
				t.Fatalf("unexpected error diagnostic: %s\nCode:\n%s", d.String(), res.Code)
			}
		}
		if !strings.Contains(res.Code, `import type { Bar } from "next/dist/shared/lib/bar";`) {
			t.Fatalf("expected inline type import rewritten without nested type modifier:\n%s", res.Code)
		}
	})

	t.Run("NextCacheAndHeadersShimmed", func(t *testing.T) {
		src := `
import { revalidatePath } from "next/cache";
import { cookies } from "next/headers";
export async function action() {
	const c = await cookies();
	revalidatePath("/");
	return c;
}
`
		res := CompileFile("action.ts", src)
		if hasW010(res.Diagnostics) {
			t.Fatalf("expected zero NN-W010 warnings for next/cache and next/headers, got: %+v", res.Diagnostics)
		}
		if strings.Count(res.Code, `from "@native-next/server"`) != 2 {
			t.Fatalf("expected next/cache and next/headers rewritten to @native-next/server:\n%s", res.Code)
		}
	})

	t.Run("RuntimeValueFromUnshimmedNextWarns", func(t *testing.T) {
		src := `
import { type AppRouterInstance, runtimeHelper } from "next/dist/shared/lib/app-router-context.shared-runtime";
export function run(r: AppRouterInstance) {
	return runtimeHelper(r);
}
`
		res := CompileFile("runtime.ts", src)
		if !hasW010(res.Diagnostics) {
			t.Fatalf("expected NN-W010 warning for runtime value import from unshimmed next/dist/* module, got: %+v", res.Diagnostics)
		}
	})

	t.Run("TypeVsValueReexport", func(t *testing.T) {
		typeReexp := `
import { AppRouterInstance } from "next/dist/shared/lib/app-router-context.shared-runtime";
export type { AppRouterInstance };
`
		if res := CompileFile("tre.ts", typeReexp); hasW010(res.Diagnostics) {
			t.Fatalf("expected zero NN-W010 for type-only re-export, got: %+v", res.Diagnostics)
		}
		valReexp := `
import { someVal } from "next/dist/shared/lib/app-router-context.shared-runtime";
export { someVal };
`
		if res := CompileFile("vre.ts", valReexp); !hasW010(res.Diagnostics) {
			t.Fatalf("expected NN-W010 for value re-export, got: %+v", res.Diagnostics)
		}
	})
}

func TestDerivedConstsAndCaptureEvents(t *testing.T) {
	src := `
import { useState } from "react";
export function OtpBox() {
	const [code, setCode] = useState("");
	const [busy, setBusy] = useState(false);
	const isComplete = code.length === 6;
	const canSubmit = isComplete && !busy;
	return (
		<div onPasteCapture={(e: any) => setCode(e.clipboardData.getData("text"))}>
			<button disabled={!canSubmit}>Verify</button>
		</div>
	);
}
`
	res := CompileFile("OtpBox.tsx", src)
	for _, d := range res.Diagnostics {
		if d.Severity == SeverityError {
			t.Fatalf("unexpected error: %s\n%s", d.String(), res.Code)
		}
	}
	for _, want := range []string{
		"const isComplete = () => (code.length === 6);",
		"const canSubmit = () => (isComplete() && !busy);",
		`addEventListener("paste",`,
		", true);",
		"if (_c & 3) {",
	} {
		if !strings.Contains(res.Code, want) {
			t.Errorf("expected compiled output to contain %q\nCode:\n%s", want, res.Code)
		}
	}
}

func TestCoalescedTextInterpolation(t *testing.T) {
	src := `
import { useState } from "react";
export function Greeting() {
  const [v1, setV1] = useState("hello");
  const [v2, setV2] = useState("world");
  return (
    <div>
      <p>This is a str {v1} {v2}</p>
      <div><span>Hi</span> This is {v1} {v2}</div>
    </div>
  );
}
`
	res := CompileFile("Greeting.tsx", src)
	if !strings.Contains(res.Code, ".textContent = `This is a str ${(v1) ?? \"\"} ${(v2) ?? \"\"}`") {
		t.Fatalf("expected sole mixed text run to coalesce into single el.textContent template literal:\n%s", res.Code)
	}
	if !strings.Contains(res.Code, ".data = ` This is ${(v1) ?? \"\"} ${(v2) ?? \"\"}`") {
		t.Fatalf("expected partial mixed text run to coalesce into single Text node template literal:\n%s", res.Code)
	}
}

func TestAnchorlessContainerOptimization(t *testing.T) {
	src := `"use client";
import { useState } from "react";
export default function ListDemo() {
  const [items, setItems] = useState([{ id: 1, name: "A" }]);
  const [show, setShow] = useState(true);
  return (
    <section>
      <ul>{items.map((x: any) => <li key={x.id}>{x.name}</li>)}</ul>
      <div>{show && <span>Visible</span>}</div>
      <p>Prefix {items.map((x: any) => <em key={x.id}>{x.name}</em>)}</p>
      <article>{show && <b>Hi</b>}<footer>Fixed</footer></article>
      <aside>{show && <i>One</i>}{items.map((x: any) => <u key={x.id}>{x.name}</u>)}</aside>
    </section>
  );
}`
	res := CompileFile("ListDemo.tsx", src)
	if len(res.Diagnostics) > 0 {
		t.Fatalf("unexpected diagnostics: %+v", res.Diagnostics)
	}
	if !strings.Contains(res.Code, "<ul></ul>") {
		t.Fatalf("expected anchorless <ul></ul> for sole containerized loop, got:\n%s", res.Code)
	}
	if !strings.Contains(res.Code, "<div></div>") {
		t.Fatalf("expected anchorless <div></div> for sole containerized conditional, got:\n%s", res.Code)
	}
	if !strings.Contains(res.Code, "<p>Prefix </p>") {
		t.Fatalf("expected anchorless <p>Prefix </p> for end-of-container dynamic child, got:\n%s", res.Code)
	}
	if !strings.Contains(res.Code, "<article><footer>Fixed</footer></article>") {
		t.Fatalf("expected fixed sibling <footer> to act as anchor with zero comment nodes, got:\n%s", res.Code)
	}
	if !strings.Contains(res.Code, "<aside><!></aside>") {
		t.Fatalf("expected exactly ONE fallback comment between two adjacent dynamic slots, got:\n%s", res.Code)
	}
}

func TestBorrowedParentSignalZeroCopy(t *testing.T) {
	src := `"use client";
import { useState } from "react";
function Badge({ count }: { count: number }) {
  return <span>{count}</span>;
}
export default function Counter() {
  const [count, setCount] = useState(0);
  return (
    <div>
      <Badge count={count} />
      <button onClick={() => setCount(count + 1)}>+</button>
    </div>
  );
}`
	res := CompileFile("Counter.tsx", src)
	if len(res.Diagnostics) > 0 {
		t.Fatalf("unexpected diagnostics: %+v", res.Diagnostics)
	}
	// Badge must NOT allocate a state frame ($f) — it borrows the parent's slot via $w(null, ...).
	badgeIdx := strings.Index(res.Code, "function Badge(")
	counterIdx := strings.Index(res.Code, "export default function Counter(")
	if badgeIdx < 0 || counterIdx < 0 {
		t.Fatalf("missing Badge or Counter:\n%s", res.Code)
	}
	badgeCode := res.Code[badgeIdx:counterIdx]
	if strings.Contains(badgeCode, "$f(") || strings.Contains(badgeCode, "$w(") {
		t.Fatalf("Badge should NOT allocate a local state frame or runtime watcher for static prop bitmask:\n%s", badgeCode)
	}
	if !strings.Contains(badgeCode, ".$u = (_m: number): void => { if (_m & 1)") || !strings.Contains(badgeCode, "(Badge as any).$m = { count: 1 };") {
		t.Fatalf("Badge should emit static prop bitmask $m and $u push hook:\n%s", badgeCode)
	}
	// Counter must pass count as a reactive getter pointing directly to local bitmask state
	// and push updates via _last.$u(Badge.$m?.["count"] || 0) without re-constructing Badge.
	counterCode := res.Code[counterIdx:]
	if !strings.Contains(counterCode, "get count() { return count; }") {
		t.Fatalf("Counter should pass reactive getter into Badge:\n%s", counterCode)
	}
	if !strings.Contains(counterCode, "_last.$u(_pm)") {
		t.Fatalf("Counter should push prop bitmask updates directly via _last.$u(_pm):\n%s", counterCode)
	}
}
