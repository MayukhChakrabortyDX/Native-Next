package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTier2SpreadRefFormSVGAndMinTags1(t *testing.T) {
	// Single-tag button with {...props}, ref, and post-spread className in a Compat-bailed component (external hook).
	src := `"use client";
import { useRef } from "react";
import { useFormContext } from "react-hook-form";

export function CustomButton({ className, ...props }: any) {
  const ctx = useFormContext();
  const innerRef = useRef<HTMLButtonElement>(null);
  return <button {...props} ref={innerRef} className={className} data-ctx={ctx.id} type="button">Go</button>;
}

export function FormCard({ onSubmit, stroke, ...props }: any) {
  const ctx = useFormContext();
  const ref = useRef<HTMLFormElement>(null);
  return (
    <form ref={ref} onSubmit={onSubmit} {...props} data-id={ctx.id}>
      <svg viewBox="0 0 24 24" strokeWidth="2">
        <path d="M0 0" stroke={stroke} />
      </svg>
    </form>
  );
}
`
	res := CompileFile("test_t2_spread.tsx", src)
	for _, d := range res.Diagnostics {
		if d.Severity == "error" {
			t.Fatalf("unexpected compiler error: %s", d.Message)
		}
	}
	if !strings.Contains(res.Code, "$blk(") {
		t.Fatalf("expected Tier 2 $blk emission, got:\n%s", res.Code)
	}
	if strings.Contains(res.Code, "_nnH(\"button\"") || strings.Contains(res.Code, "_nnH(\"form\"") {
		t.Fatalf("expected <button> and <form> to compile to Tier 2 $blk, not _nnH:\n%s", res.Code)
	}
	// OP_SPREAD (8) and OP_REF (9) must be present in ops tables
	if !strings.Contains(res.Code, ",8,") || !strings.Contains(res.Code, ",9,") {
		t.Fatalf("expected OP_SPREAD (8) and OP_REF (9) opcodes in $blk:\n%s", res.Code)
	}
	// SVG camelCase presentation attr strokeWidth -> stroke-width
	if !strings.Contains(res.Code, `stroke-width=\"2\"`) {
		t.Fatalf("expected stroke-width=\"2\" in SVG template:\n%s", res.Code)
	}
}

func TestTier0LucideIconFolding(t *testing.T) {
	// Create a synthetic node_modules/lucide-react/dist/esm fixture in t.TempDir()
	tmp := t.TempDir()
	esmDir := filepath.Join(tmp, "node_modules", "lucide-react", "dist", "esm")
	iconsDir := filepath.Join(esmDir, "icons")
	if err := os.MkdirAll(iconsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	entryJS := `export { default as ChevronRight, default as ChevronRightIcon } from './icons/chevron-right.mjs';
export { default as Search } from './icons/search.mjs';
export { default as MoreVertical } from './icons/more-vertical.mjs';
`
	chevronJS := `const __iconData = {
  name: "chevron-right",
  size: 24,
  node: [["path", { d: "m9 18 6-6-6-6", key: "mthhwq" }]]
};
export { __iconData };
`
	searchJS := `const __iconData = {
  name: "search",
  size: 24,
  node: [["circle", { cx: "11", cy: "11", r: "8", key: "c1" }], ["path", { d: "m21 21-4.3-4.3", key: "p1" }]]
};
export { __iconData };
`
	ellipsisJS := `const __iconData = {
  name: "ellipsis-vertical",
  size: 24,
  node: [["circle", { cx: "12", cy: "12", r: "1", key: "c1" }]]
};
export { __iconData };
`
	moreVertJS := `export { default } from './ellipsis-vertical.mjs';`

	if err := os.WriteFile(filepath.Join(esmDir, "lucide-react.mjs"), []byte(entryJS), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(iconsDir, "chevron-right.mjs"), []byte(chevronJS), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(iconsDir, "search.mjs"), []byte(searchJS), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(iconsDir, "ellipsis-vertical.mjs"), []byte(ellipsisJS), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(iconsDir, "more-vertical.mjs"), []byte(moreVertJS), 0o644); err != nil {
		t.Fatal(err)
	}

	// Case 1: Pure static + dynamic className + alias icon -> 100% folded, ZERO lucide-react import!
	file1 := filepath.Join(tmp, "src", "Panel.tsx")
	src1 := `"use client";
import { ChevronRight as RightIcon, MoreVertical } from "lucide-react";

export function Panel({ active }: { active: boolean }) {
  return (
    <button className="btn">
      <RightIcon className="size-4" size={16} />
      <MoreVertical className={active ? "text-red" : "text-gray"} />
    </button>
  );
}
`
	res1 := CompileFile(file1, src1)
	for _, d := range res1.Diagnostics {
		if d.Severity == "error" {
			t.Fatalf("unexpected compiler error in Case 1: %s", d.Message)
		}
	}
	if strings.Contains(res1.Code, `from "lucide-react"`) {
		t.Fatalf("expected lucide-react import to be completely stripped when all icons fold, got:\n%s", res1.Code)
	}
	if !strings.Contains(res1.Code, `d=\"m9 18 6-6-6-6\"`) || !strings.Contains(res1.Code, `width=\"16\"`) {
		t.Fatalf("expected folded ChevronRight SVG path and size=16 in template, got:\n%s", res1.Code)
	}
	if !strings.Contains(res1.Code, `lucide lucide-ellipsis-vertical `) {
		t.Fatalf("expected aliased MoreVertical to fold with dynamic className prefix, got:\n%s", res1.Code)
	}

	// Case 2: Mixed JSX-only icon (ChevronRight) + value-referenced icon (Search) -> keeps ONLY Search!
	file2 := filepath.Join(tmp, "src", "Nav.tsx")
	src2 := `"use client";
import { ChevronRight, Search } from "lucide-react";

export const NAV_CONFIG = { icon: Search };

export function NavItem() {
  return <div><ChevronRight className="size-4" /></div>;
}
`
	res2 := CompileFile(file2, src2)
	for _, d := range res2.Diagnostics {
		if d.Severity == "error" {
			t.Fatalf("unexpected compiler error in Case 2: %s", d.Message)
		}
	}
	if !strings.Contains(res2.Code, `import { Search } from "lucide-react";`) {
		t.Fatalf("expected value-referenced Search import to be preserved, got:\n%s", res2.Code)
	}
	if strings.Contains(res2.Code, "ChevronRight") {
		t.Fatalf("expected folded ChevronRight to be completely eliminated, got:\n%s", res2.Code)
	}
}
