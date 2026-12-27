package compiler

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTier15StatelessWrapperInliningAndSizeGate(t *testing.T) {
	root := filepath.Clean("/proj")
	cardPath := filepath.Join(root, "src", "components", "ui", "card.tsx")
	pagePath := filepath.Join(root, "src", "app", "page.tsx")

	cardSrc := `import * as React from "react";
import { cn } from "cn";

function CardHeader({ className, ...props }: React.ComponentProps<"div">) {
  return <div data-slot="card-header" className={cn("grid gap-1 px-4", className)} {...props} />;
}

function CardTitle({ className, ...props }: React.ComponentProps<"div">) {
  return <div data-slot="card-title" className={cn("text-base font-medium", className)} {...props} />;
}

function CardContent({ className, ...props }: React.ComponentProps<"div">) {
  return <div data-slot="card-content" className={cn("px-4", className)} {...props} />;
}

export { CardHeader, CardTitle, CardContent };
`
	pageSrc := `"use client";
import { CardHeader, CardTitle, CardContent } from "@/components/ui/card";

export function Dashboard({ extra }: { extra?: string }) {
  return (
    <section>
      <CardHeader className="pb-2">
        <CardTitle>Revenue</CardTitle>
      </CardHeader>
      <CardContent className={extra} id="c1">
        <p>$42,000</p>
      </CardContent>
    </section>
  );
}
`
	sources := map[string]string{
		cardPath: cardSrc,
		pagePath: pageSrc,
	}
	known := map[string]bool{
		cardPath: true,
		pagePath: true,
	}

	wrappers := AnalyzeStatelessWrappers(sources, root)
	if len(wrappers) != 3 {
		t.Fatalf("expected 3 eligible wrappers, got %d: %#v", len(wrappers), wrappers)
	}

	inlined, count := InlineStatelessWrappers(pagePath, pageSrc, wrappers, root, known)
	if count != 3 {
		t.Fatalf("expected 3 inlined call sites, got %d\n%s", count, inlined)
	}
	// Unused card.tsx import must be stripped completely
	if strings.Contains(inlined, "@/components/ui/card") {
		t.Fatalf("expected unused wrapper import to be stripped, got:\n%s", inlined)
	}
	// CardTitle had no className -> pure static className, 0 cn() call
	if !strings.Contains(inlined, `<div data-slot="card-title" className="text-base font-medium">Revenue</div>`) {
		t.Fatalf("expected CardTitle to inline with static className, got:\n%s", inlined)
	}
	// CardHeader and CardContent had className -> __nnCn injected
	if !strings.Contains(inlined, `import { cn as __nnCn } from "cn";`) {
		t.Fatalf("expected __nnCn import injection, got:\n%s", inlined)
	}
	// Compile the inlined file to verify zero TS syntax errors and pure Tier 1 AOT output!
	res := CompileFile(pagePath, inlined)
	for _, d := range res.Diagnostics {
		if d.Severity == "error" {
			t.Fatalf("unexpected compiler error on inlined output: %s\n%s", d.Message, res.Code)
		}
	}
	// OptimizeCNCalls should have added the empty-className fast path for `extra`!
	if !strings.Contains(res.Code, `$p.extra ? __nnCn("px-4", $p.extra) : "px-4"`) {
		t.Fatalf("expected cn() empty fast-path on dynamic className prop, got:\n%s", res.Code)
	}
}

func TestOptimizeCNCalls(t *testing.T) {
	src := `import { cn } from "@/lib/utils";
export function Box({ className, active }: { className?: string; active: boolean }) {
  const a = cn("flex gap-2");
  const b = cn("p-4 rounded", className);
  const c = cn("p-4", active && "bg-red");
  return <div className={b}>{a}{c}</div>;
}
`
	out, changed := OptimizeCNCalls("box.tsx", src)
	if !changed {
		t.Fatal("expected OptimizeCNCalls to rewrite cn() calls")
	}
	if !strings.Contains(out, `const a = "flex gap-2";`) {
		t.Fatalf("expected 1-arg literal cn() to fold, got:\n%s", out)
	}
	if !strings.Contains(out, `const b = (className ? cn("p-4 rounded", className) : "p-4 rounded");`) {
		t.Fatalf("expected 2-arg cn() empty fast-path, got:\n%s", out)
	}
	// Complex 2nd arg (`active && "bg-red"`) must NOT be double-evaluated
	if !strings.Contains(out, `const c = cn("p-4", active && "bg-red");`) {
		t.Fatalf("expected complex 2nd arg cn() to remain untouched, got:\n%s", out)
	}
}
