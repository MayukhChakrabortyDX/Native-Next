package compiler

import (
	"strings"
	"testing"
)

func TestComponentTemplateCoalescing(t *testing.T) {
	badge := `export default function Badge({ label = "New" }: { label?: string }) {
  return <span className="badge">{label}</span>;
}`
	header := `import Badge from "./Badge";
export default function Header() {
  return <header><h1>App</h1><Badge label="2027" /></header>;
}`
	counter := `import { useState } from "react";
export default function Counter() {
  const [n, setN] = useState(0);
  return <button onClick={() => setN(n + 1)}>{n}</button>;
}`

	sources := map[string]string{
		"Badge.tsx":   badge,
		"Header.tsx":  header,
		"Counter.tsx": counter,
	}

	cands := AnalyzeStaticComponents(sources)
	if _, ok := cands["Badge"]; !ok {
		t.Fatalf("expected Badge to be eligible for coalescing, got %v", cands)
	}
	if _, ok := cands["Counter"]; ok {
		t.Fatalf("expected stateful Counter NOT to be coalesced")
	}

	out, count := CoalesceJSX("Header.tsx", header, cands)
	if count != 1 {
		t.Fatalf("expected 1 coalesced site, got %d", count)
	}
	if !strings.Contains(out, `<span class="badge">2027</span>`) {
		t.Errorf("expected coalesced Badge HTML in Header:\n%s", out)
	}
}

func TestCoalesceRespectsDRYBudget(t *testing.T) {
	chip := `export default function Chip({ text }: { text: string }) {
  return <span className="chip">{text}</span>;
}`
	page := `import Chip from "./Chip";
export default function Page() {
  return <div><Chip text="a" /><Chip text="b" /><Chip text="c" /><Chip text="d" /></div>;
}`
	cands := AnalyzeStaticComponents(map[string]string{
		"Chip.tsx": chip,
		"Page.tsx": page,
	})
	if _, ok := cands["Chip"]; ok {
		t.Errorf("expected Chip (4 uses > MaxCoalesceUses=%d) to stay DRY and NOT be coalesced", MaxCoalesceUses)
	}
}
