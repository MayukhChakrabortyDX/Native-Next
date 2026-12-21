package bundle

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadClientDefinePrecedenceAndIsolation(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".env", "NEXT_PUBLIC_A=base\nNEXT_PUBLIC_B=base\nSECRET_KEY=topsecret\n")
	write(".env.production", "NEXT_PUBLIC_A=prod\nNEXT_PUBLIC_C=prod\n")
	write(".env.local", "NEXT_PUBLIC_B=local\n")
	write(".env.production.local", "NEXT_PUBLIC_C=prodlocal\n")

	t.Setenv("NEXT_PUBLIC_A", "from_os")

	def := loadClientDefine(dir)
	if def["process.env.NODE_ENV"] != `"production"` {
		t.Fatalf("NODE_ENV = %q, want %q", def["process.env.NODE_ENV"], `"production"`)
	}
	if def["process.env.NEXT_PUBLIC_A"] != `"from_os"` {
		t.Fatalf("NEXT_PUBLIC_A = %q, want %q", def["process.env.NEXT_PUBLIC_A"], `"from_os"`)
	}
	if def["process.env.NEXT_PUBLIC_B"] != `"local"` {
		t.Fatalf("NEXT_PUBLIC_B = %q, want %q", def["process.env.NEXT_PUBLIC_B"], `"local"`)
	}
	if def["process.env.NEXT_PUBLIC_C"] != `"prodlocal"` {
		t.Fatalf("NEXT_PUBLIC_C = %q, want %q", def["process.env.NEXT_PUBLIC_C"], `"prodlocal"`)
	}
	if _, leaked := def["process.env.SECRET_KEY"]; leaked {
		t.Fatalf("private server env var SECRET_KEY leaked into client define!")
	}
}
