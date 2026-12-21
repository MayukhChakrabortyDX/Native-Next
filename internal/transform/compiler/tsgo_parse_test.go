package compiler

import "testing"

func TestOfficialTSGoASTParse(t *testing.T) {
	src := `import { useState } from "react";
export default function Counter({ step = 1 }: { step?: number }) {
  const [count, setCount] = useState(0);
  return <button onClick={() => setCount(c => c + step)}>{count}</button>;
}`
	sf := ParseTSX("Counter.tsx", src)
	if sf == nil {
		t.Fatal("expected non-nil SourceFile from official TypeScript/tsc AST")
	}
	if sf.Statements == nil || len(sf.Statements.Nodes) != 2 {
		t.Fatalf("expected 2 top-level statements (import + export default function), got %v", sf.Statements)
	}
	t.Logf("Parsed Counter.tsx via official Microsoft TypeScript/tsc AST: %d statements", len(sf.Statements.Nodes))
}
