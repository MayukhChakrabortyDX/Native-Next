package deps

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAnalyzeTiers(t *testing.T) {
	dir := t.TempDir()
	// Root package.json
	rootPkg := `{
		"dependencies": {
			"next": "16.5.3",
			"react": "19.3.1",
			"react-dom": "19.3.1",
			"lucide-react": "0.500.0",
			"clsx": "2.1.1"
		}
	}`
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(rootPkg), 0o644); err != nil {
		t.Fatal(err)
	}
	// Simulated node_modules/lucide-react (peerDep on react)
	lucideDir := filepath.Join(dir, "node_modules", "lucide-react")
	if err := os.MkdirAll(lucideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lucideDir, "package.json"), []byte(`{"peerDependencies":{"react":"^18 || ^19"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// Simulated node_modules/clsx (pure JS)
	clsxDir := filepath.Join(dir, "node_modules", "clsx")
	if err := os.MkdirAll(clsxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clsxDir, "package.json"), []byte(`{"name":"clsx"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	rep := Analyze(dir)
	if rep.PureCount != 1 {
		t.Errorf("expected 1 pure dep (clsx), got %d", rep.PureCount)
	}
	if rep.CompatCount != 1 {
		t.Errorf("expected 1 compat dep (lucide-react), got %d", rep.CompatCount)
	}
	byName := map[string]Tier{}
	for _, d := range rep.Deps {
		byName[d.Name] = d.Tier
	}
	if byName["next"] != TierBuiltin || byName["react"] != TierBuiltin || byName["react-dom"] != TierBuiltin {
		t.Errorf("expected next/react/react-dom as builtin, got %v", byName)
	}
	if byName["lucide-react"] != TierReactCompat {
		t.Errorf("expected lucide-react as react-compat, got %v", byName["lucide-react"])
	}
	if byName["clsx"] != TierPure {
		t.Errorf("expected clsx as pure, got %v", byName["clsx"])
	}
}
