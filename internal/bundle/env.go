package bundle

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
)

// loadClientDefine builds the esbuild Define map for the client bundle following
// Next.js production `.env*` precedence (highest to lowest):
//  1. Process environment (`os.Environ()`)
//  2. `.env.production.local`
//  3. `.env.local`
//  4. `.env.production`
//  5. `.env`
//
// Security invariant: ONLY `process.env.NODE_ENV` and `NEXT_PUBLIC_*` keys are
// ever inlined into client bundles. Private server env vars are never leaked.
func loadClientDefine(projectDir string) map[string]string {
	merged := loadNextEnvFiles(projectDir)

	define := map[string]string{
		"process.env.NODE_ENV": `"production"`,
	}
	for k, v := range merged {
		if strings.HasPrefix(k, "NEXT_PUBLIC_") {
			define["process.env."+k] = fmt.Sprintf("%q", v)
		}
	}
	// Process environment has the highest precedence and overrides `.env*` files.
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(k, "NEXT_PUBLIC_") {
			define["process.env."+k] = fmt.Sprintf("%q", v)
		}
	}
	define["process.env"] = `{}`
	return define
}

// loadNextEnvFiles reads `.env*` files using `github.com/joho/godotenv`
// (no manual dotenv parsing) in Next.js production precedence order.
func loadNextEnvFiles(projectDir string) map[string]string {
	out := map[string]string{}
	// Lowest to highest priority so later files override earlier ones.
	files := []string{
		".env",
		".env.production",
		".env.local",
		".env.production.local",
	}
	for _, name := range files {
		p := filepath.Join(projectDir, name)
		vars, err := godotenv.Read(p)
		if err != nil {
			continue
		}
		for k, v := range vars {
			out[k] = v
		}
	}
	return out
}
