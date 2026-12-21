package dev

import (
	"reflect"
	"regexp"
	"testing"
)

func TestValidateRuntime(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
		ok   bool
	}{
		{"", "", true},
		{"node", "node", true},
		{"BUN", "bun", true},
		{"deno", "deno", true},
		{"python", "", false},
	} {
		got, err := ValidateRuntime(tc.in)
		if tc.ok && (err != nil || got != tc.want) {
			t.Fatalf("ValidateRuntime(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
		if !tc.ok && err == nil {
			t.Fatalf("ValidateRuntime(%q) succeeded, want error", tc.in)
		}
	}
}

func TestExtractRouteParams(t *testing.T) {
	reSingle := regexp.MustCompile(`^/api/ticketing/([^/]+)/members/?$`)
	m1 := reSingle.FindStringSubmatch("/api/ticketing/jira/members")
	got1 := extractRouteParams(m1, []funcParamSpec{{Name: "provider"}})
	if !reflect.DeepEqual(got1, map[string]any{"provider": "jira"}) {
		t.Fatalf("single param = %#v, want map[provider:jira]", got1)
	}

	reCatch := regexp.MustCompile(`^/api/v1/(.+)/?$`)
	m2 := reCatch.FindStringSubmatch("/api/v1/historical/periods")
	got2 := extractRouteParams(m2, []funcParamSpec{{Name: "path", CatchAll: true}})
	if !reflect.DeepEqual(got2, map[string]any{"path": []string{"historical", "periods"}}) {
		t.Fatalf("catch-all param = %#v, want map[path:[historical periods]]", got2)
	}
}

func TestIsStaticAssetPath(t *testing.T) {
	if !isStaticAssetPath("/atomity-logo-white.svg") || !isStaticAssetPath("/_nn/entry-123.js") {
		t.Fatal("expected static assets to bypass middleware")
	}
	if isStaticAssetPath("/") || isStaticAssetPath("/api/v1/events") || isStaticAssetPath("/signin") {
		t.Fatal("expected page/API routes NOT to bypass middleware")
	}
}
