package transform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTransformCSSModuleUsesRealLexer(t *testing.T) {
	dir := t.TempDir()
	cssPath := filepath.Join(dir, "Card.module.css")
	raw := `/* .commented should NOT be hashed */
@import "./base.css";
.card {
  background: url(./logo.png);
  content: "foo.bar";
}
.title:hover { color: red; }
`
	if err := os.WriteFile(cssPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	scoped, js := transformCSSModule("Card.module.css", cssPath)
	if !strings.Contains(scoped, "url(./logo.png)") {
		t.Errorf("URL was mangled in CSS module:\n%s", scoped)
	}
	if !strings.Contains(scoped, `@import "./base.css"`) {
		t.Errorf("@import was mangled in CSS module:\n%s", scoped)
	}
	if !strings.Contains(scoped, `"foo.bar"`) {
		t.Errorf("string literal was mangled in CSS module:\n%s", scoped)
	}
	if !strings.Contains(scoped, ".card_") || !strings.Contains(scoped, ".title_") {
		t.Errorf("expected scoped .card_ and .title_ selectors:\n%s", scoped)
	}
	if strings.Contains(js, "png") || strings.Contains(js, "commented") || strings.Contains(js, "bar") {
		t.Errorf("unexpected non-selector keys leaked into JS class map:\n%s", js)
	}
}
