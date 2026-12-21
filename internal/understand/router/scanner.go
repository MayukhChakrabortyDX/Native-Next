package router

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Route represents a discovered Next.js 16 App Router page route.
type Route struct {
	URLPath       string            // e.g. "/", "/about", "/blog/[slug]"
	Regex         string            // e.g. "^/blog/([^/]+)$"
	ParamNames    []string          // e.g. ["slug"]
	PageFile      string            // absolute path to page.{tsx,ts,jsx,js}
	Layouts       []string          // ordered root -> leaf layout files
	Templates     []string          // ordered root -> leaf template files (re-mount on nav)
	Loading       string
	ErrorFile     string
	ParallelSlots map[string]string // @slot name -> page.tsx / default.tsx
	Title         string
	IsDynamic     bool
	IsIntercept   bool // soft-navigation-only intercepting route `(.)`, `(..)`, `(...)`
}

// APIRoute represents an App Router route handler (`route.{ts,js}`).
type APIRoute struct {
	URLPath string
	Regex   string
	File    string
}

// Manifest is the complete App Router scan result.
type Manifest struct {
	ProjectDir     string
	AppDir         string
	PublicDir      string
	GlobalCSS      []string
	Routes         []Route
	APIRoutes        []APIRoute
	NotFoundFile     string
	ForbiddenFile    string
	UnauthorizedFile string
	GlobalError      string
	RootLayout     string
	MiddlewareFile string // middleware.{ts,js} or proxy.{ts,js}
	MetadataFiles  []string
}

var (
	groupRe        = regexp.MustCompile(`^\([^)]+\)$`)
	interceptRe    = regexp.MustCompile(`^\(\.\.\.\)|^\(\.\.\)|^\(\.\)`)
	optCatchAllRe  = regexp.MustCompile(`^\[\[\.\.\.([^\]]+)\]\]$`)
	catchAllRe     = regexp.MustCompile(`^\[\.\.\.([^\]]+)\]$`)
	dynamicSegRe   = regexp.MustCompile(`^\[([^\]]+)\]$`)
	pageFileRe        = regexp.MustCompile(`^page\.(tsx|ts|jsx|js)$`)
	layoutFileRe      = regexp.MustCompile(`^layout\.(tsx|ts|jsx|js)$`)
	templateFileRe    = regexp.MustCompile(`^template\.(tsx|ts|jsx|js)$`)
	loadingFileRe     = regexp.MustCompile(`^loading\.(tsx|ts|jsx|js)$`)
	errorFileRe       = regexp.MustCompile(`^error\.(tsx|ts|jsx|js)$`)
	globalErrorFileRe = regexp.MustCompile(`^global-error\.(tsx|ts|jsx|js)$`)
	notFoundFileRe     = regexp.MustCompile(`^not-found\.(tsx|ts|jsx|js)$`)
	forbiddenFileRe    = regexp.MustCompile(`^forbidden\.(tsx|ts|jsx|js)$`)
	unauthorizedFileRe = regexp.MustCompile(`^unauthorized\.(tsx|ts|jsx|js)$`)
	defaultFileRe      = regexp.MustCompile(`^default\.(tsx|ts|jsx|js)$`)
	routeFileRe       = regexp.MustCompile(`^route\.(ts|js)$`)
	metadataFileRe    = regexp.MustCompile(`^(robots\.(txt|ts|js)|sitemap\.(xml|ts|js)|favicon\.ico|icon\.(png|svg|ico|ts|js)|opengraph-image\.(png|jpg|ts|js))$`)
)

// Scan inspects projectDir for a Next.js App Router structure (`src/app` or `app`).
func Scan(projectDir string) (*Manifest, error) {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, err
	}

	appDir := filepath.Join(absDir, "src", "app")
	if info, err := os.Stat(appDir); err != nil || !info.IsDir() {
		appDir = filepath.Join(absDir, "app")
		if info, err := os.Stat(appDir); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("no Next.js App Router directory found at %s/src/app or %s/app", absDir, absDir)
		}
	}

	m := &Manifest{
		ProjectDir: absDir,
		AppDir:     appDir,
	}

	pubDir := filepath.Join(absDir, "public")
	if info, err := os.Stat(pubDir); err == nil && info.IsDir() {
		m.PublicDir = pubDir
	}

	// Detect root middleware.{ts,js} or proxy.{ts,js} (Next.js 16)
	for _, baseDir := range []string{filepath.Join(absDir, "src"), absDir} {
		for _, name := range []string{"proxy.ts", "proxy.js", "middleware.ts", "middleware.js"} {
			cand := filepath.Join(baseDir, name)
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				m.MiddlewareFile = cand
				break
			}
		}
		if m.MiddlewareFile != "" {
			break
		}
	}

	// Collect layouts/templates/loading/error/parallel-slot files by directory.
	layoutsByDir := map[string]string{}
	templatesByDir := map[string]string{}
	loadingByDir := map[string]string{}
	errorByDir := map[string]string{}
	parallelPagesByDir := map[string]map[string]string{}
	parallelDefaultsByDir := map[string]map[string]string{}
	var pageFiles []string
	var interceptPageFiles []string
	var apiFiles []string

	err = filepath.WalkDir(appDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if name == "node_modules" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return filepath.SkipDir
			}
			return nil
		}
		base := d.Name()
		dir := filepath.Dir(path)
		parentName := filepath.Base(dir)

		// Parallel routes (@slot/page.tsx or @slot/default.tsx)
		if strings.HasPrefix(parentName, "@") && (pageFileRe.MatchString(base) || defaultFileRe.MatchString(base)) {
			slotName := strings.TrimPrefix(parentName, "@")
			ownerDir := filepath.Dir(dir)
			if pageFileRe.MatchString(base) {
				if parallelPagesByDir[ownerDir] == nil {
					parallelPagesByDir[ownerDir] = map[string]string{}
				}
				parallelPagesByDir[ownerDir][slotName] = path
			} else {
				if parallelDefaultsByDir[ownerDir] == nil {
					parallelDefaultsByDir[ownerDir] = map[string]string{}
				}
				parallelDefaultsByDir[ownerDir][slotName] = path
			}
			return nil
		}
		if relToApp, relErr := filepath.Rel(appDir, dir); relErr == nil {
			inSlot := false
			inIntercept := false
			for _, seg := range strings.Split(filepath.ToSlash(relToApp), "/") {
				if strings.HasPrefix(seg, "@") {
					inSlot = true
				}
				if interceptRe.MatchString(seg) {
					inIntercept = true
				}
			}
			if inIntercept {
				if pageFileRe.MatchString(base) {
					interceptPageFiles = append(interceptPageFiles, path)
				}
				return nil
			}
			if inSlot {
				return nil
			}
		}

		switch {
		case pageFileRe.MatchString(base):
			pageFiles = append(pageFiles, path)
		case layoutFileRe.MatchString(base):
			layoutsByDir[dir] = path
			if dir == appDir {
				m.RootLayout = path
			}
		case templateFileRe.MatchString(base):
			templatesByDir[dir] = path
		case loadingFileRe.MatchString(base):
			loadingByDir[dir] = path
		case globalErrorFileRe.MatchString(base) && dir == appDir:
			m.GlobalError = path
		case errorFileRe.MatchString(base):
			errorByDir[dir] = path
		case notFoundFileRe.MatchString(base) && dir == appDir:
			m.NotFoundFile = path
		case forbiddenFileRe.MatchString(base) && dir == appDir:
			m.ForbiddenFile = path
		case unauthorizedFileRe.MatchString(base) && dir == appDir:
			m.UnauthorizedFile = path
		case routeFileRe.MatchString(base):
			apiFiles = append(apiFiles, path)
		case metadataFileRe.MatchString(base) && dir == appDir:
			m.MetadataFiles = append(m.MetadataFiles, path)
		case strings.HasSuffix(base, ".css"):
			m.GlobalCSS = append(m.GlobalCSS, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	for _, pf := range pageFiles {
		pageDir := filepath.Dir(pf)
		relDir, err := filepath.Rel(appDir, pageDir)
		if err != nil {
			return nil, err
		}
		urlPath, regex, params, isDyn := buildRoutePattern(relDir)
		m.Routes = append(m.Routes, Route{
			URLPath:       urlPath,
			Regex:         regex,
			ParamNames:    params,
			PageFile:      pf,
			Layouts:       collectAncestors(appDir, pageDir, layoutsByDir),
			Templates:     collectAncestors(appDir, pageDir, templatesByDir),
			Loading:       nearestAncestor(appDir, pageDir, loadingByDir),
			ErrorFile:     nearestAncestor(appDir, pageDir, errorByDir),
			ParallelSlots: collectParallelSlots(appDir, pageDir, parallelPagesByDir, parallelDefaultsByDir),
			IsDynamic:     isDyn,
		})
	}

	for _, ipf := range interceptPageFiles {
		pageDir := filepath.Dir(ipf)
		relDir, err := filepath.Rel(appDir, pageDir)
		if err != nil {
			return nil, err
		}
		urlPath, regex, params, isDyn := buildInterceptRoutePattern(relDir)
		m.Routes = append(m.Routes, Route{
			URLPath:       urlPath,
			Regex:         regex,
			ParamNames:    params,
			PageFile:      ipf,
			Layouts:       collectAncestors(appDir, pageDir, layoutsByDir),
			Templates:     collectAncestors(appDir, pageDir, templatesByDir),
			Loading:       nearestAncestor(appDir, pageDir, loadingByDir),
			ErrorFile:     nearestAncestor(appDir, pageDir, errorByDir),
			ParallelSlots: collectParallelSlots(appDir, pageDir, parallelPagesByDir, parallelDefaultsByDir),
			IsDynamic:     isDyn,
			IsIntercept:   true,
		})
	}

	for _, af := range apiFiles {
		relDir, err := filepath.Rel(appDir, filepath.Dir(af))
		if err != nil {
			return nil, err
		}
		urlPath, regex, _, _ := buildRoutePattern(relDir)
		m.APIRoutes = append(m.APIRoutes, APIRoute{
			URLPath: urlPath,
			Regex:   regex,
			File:    af,
		})
	}

	// Sort both page routes and API routes by Next.js 16 segment specificity:
	// static segments before [param] before [...slug] before [[...slug]].
	sort.Slice(m.Routes, func(i, j int) bool {
		return compareRouteSpecificity(m.Routes[i].URLPath, m.Routes[j].URLPath)
	})

	sort.Slice(m.APIRoutes, func(i, j int) bool {
		return compareRouteSpecificity(m.APIRoutes[i].URLPath, m.APIRoutes[j].URLPath)
	})

	return m, nil
}

// routeSegmentRank returns Next.js 16 App Router specificity rank for a URL segment:
// 0 = static, 1 = dynamic [param], 2 = catch-all [...slug], 3 = optional catch-all [[...slug]].
func routeSegmentRank(seg string) int {
	if optCatchAllRe.MatchString(seg) {
		return 3
	}
	if catchAllRe.MatchString(seg) {
		return 2
	}
	if dynamicSegRe.MatchString(seg) {
		return 1
	}
	return 0
}

// compareRouteSpecificity reports whether route path a is more specific than b
// according to Next.js 16 App Router precedence rules.
func compareRouteSpecificity(a, b string) bool {
	if a == b {
		return false
	}
	aSegs := splitRouteSegments(a)
	bSegs := splitRouteSegments(b)

	// Static routes (no dynamic/catch-all segments at all) always precede dynamic routes
	// when comparing routes of different lengths, unless one is a prefix with a catch-all.
	minLen := len(aSegs)
	if len(bSegs) < minLen {
		minLen = len(bSegs)
	}
	for i := 0; i < minLen; i++ {
		ra := routeSegmentRank(aSegs[i])
		rb := routeSegmentRank(bSegs[i])
		if ra != rb {
			return ra < rb
		}
		if ra == 0 && aSegs[i] != bSegs[i] {
			// Both static at this position; continue checking whether one has a dynamic
			// segment later vs purely static, or fall through to overall specificity.
		}
	}

	// Count max rank (static=0 < dynamic=1 < catch-all=2 < optional-catch-all=3)
	aMax, bMax := 0, 0
	for _, s := range aSegs {
		if r := routeSegmentRank(s); r > aMax {
			aMax = r
		}
	}
	for _, s := range bSegs {
		if r := routeSegmentRank(s); r > bMax {
			bMax = r
		}
	}
	if aMax != bMax {
		return aMax < bMax
	}

	// Longer (more specific) paths first, then deterministic lexicographical order.
	if len(aSegs) != len(bSegs) {
		return len(aSegs) > len(bSegs)
	}
	if len(a) != len(b) {
		return len(a) > len(b)
	}
	return a < b
}

func splitRouteSegments(urlPath string) []string {
	trimmed := strings.Trim(urlPath, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func buildRoutePattern(relDir string) (urlPath string, regex string, params []string, isDynamic bool) {
	if relDir == "." || relDir == "" {
		return "/", "^/$", nil, false
	}
	rawSegs := strings.Split(filepath.ToSlash(relDir), "/")
	var urlSegs []string
	var reSegs []string

	for _, seg := range rawSegs {
		if seg == "" || groupRe.MatchString(seg) {
			// Route groups `(marketing)` don't affect the URL path.
			continue
		}
		if interceptRe.MatchString(seg) {
			// Intercepting route prefix `(.)`, `(..)`, `(...)` stripped for canonical URL matching.
			seg = interceptRe.ReplaceAllString(seg, "")
			if seg == "" {
				continue
			}
		}
		if m := optCatchAllRe.FindStringSubmatch(seg); m != nil {
			isDynamic = true
			params = append(params, m[1])
			urlSegs = append(urlSegs, seg)
			if len(reSegs) == 0 {
				return "/" + strings.Join(urlSegs, "/"), "^(?:/(.*))?$", params, true
			}
			return "/" + strings.Join(urlSegs, "/"), "^/" + strings.Join(reSegs, "/") + "(?:/(.*))?$", params, true
		}
		if m := catchAllRe.FindStringSubmatch(seg); m != nil {
			isDynamic = true
			params = append(params, m[1])
			urlSegs = append(urlSegs, seg)
			reSegs = append(reSegs, "(.+)")
			continue
		}
		if m := dynamicSegRe.FindStringSubmatch(seg); m != nil {
			isDynamic = true
			params = append(params, m[1])
			urlSegs = append(urlSegs, seg)
			reSegs = append(reSegs, "([^/]+)")
			continue
		}
		urlSegs = append(urlSegs, seg)
		reSegs = append(reSegs, regexp.QuoteMeta(seg))
	}

	if len(urlSegs) == 0 {
		return "/", "^/$", nil, false
	}
	return "/" + strings.Join(urlSegs, "/"), "^/" + strings.Join(reSegs, "/") + "$", params, isDynamic
}

func collectAncestors(root, dir string, byDir map[string]string) []string {
	var rev []string
	cur := dir
	for {
		if f, ok := byDir[cur]; ok {
			rev = append(rev, f)
		}
		if cur == root {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	// Reverse to root -> leaf order
	out := make([]string, len(rev))
	for i := range rev {
		out[i] = rev[len(rev)-1-i]
	}
	return out
}

func nearestAncestor(root, dir string, byDir map[string]string) string {
	cur := dir
	for {
		if f, ok := byDir[cur]; ok {
			return f
		}
		if cur == root {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return ""
}

// collectParallelSlots resolves all `@slot` components visible to a route:
// exact directory uses `@slot/page.tsx` (falling back to `@slot/default.tsx`),
// while ancestor directories use `@slot/default.tsx` (falling back to `@slot/page.tsx`).
func collectParallelSlots(root, pageDir string, pagesByDir, defaultsByDir map[string]map[string]string) map[string]string {
	var out map[string]string
	cur := pageDir
	for {
		isExact := cur == pageDir
		if isExact {
			for slot, f := range defaultsByDir[cur] {
				if out == nil {
					out = map[string]string{}
				}
				if _, ok := out[slot]; !ok {
					out[slot] = f
				}
			}
			for slot, f := range pagesByDir[cur] {
				if out == nil {
					out = map[string]string{}
				}
				out[slot] = f
			}
		} else {
			for slot, f := range pagesByDir[cur] {
				if out == nil {
					out = map[string]string{}
				}
				if _, ok := out[slot]; !ok {
					out[slot] = f
				}
			}
			for slot, f := range defaultsByDir[cur] {
				if out == nil {
					out = map[string]string{}
				}
				out[slot] = f
			}
		}
		if cur == root {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return out
}

// buildInterceptRoutePattern resolves Next.js 16 intercepting route prefixes:
// `(.)seg` (same level), `(..)seg` (one level up), `(..)(..)seg` (two levels up), `(...)seg` (app root).
func buildInterceptRoutePattern(relDir string) (urlPath string, regex string, params []string, isDynamic bool) {
	rawSegs := strings.Split(filepath.ToSlash(relDir), "/")
	var resolved []string
	for _, seg := range rawSegs {
		if seg == "" || strings.HasPrefix(seg, "@") || groupRe.MatchString(seg) {
			continue
		}
		switch {
		case strings.HasPrefix(seg, "(...)"):
			resolved = nil
			if rest := strings.TrimPrefix(seg, "(...)"); rest != "" {
				resolved = append(resolved, rest)
			}
		case strings.HasPrefix(seg, "(..)(..)"):
			if len(resolved) >= 2 {
				resolved = resolved[:len(resolved)-2]
			} else {
				resolved = nil
			}
			if rest := strings.TrimPrefix(seg, "(..)(..)"); rest != "" {
				resolved = append(resolved, rest)
			}
		case strings.HasPrefix(seg, "(..)"):
			if len(resolved) >= 1 {
				resolved = resolved[:len(resolved)-1]
			}
			if rest := strings.TrimPrefix(seg, "(..)"); rest != "" {
				resolved = append(resolved, rest)
			}
		case strings.HasPrefix(seg, "(.)"):
			if rest := strings.TrimPrefix(seg, "(.)"); rest != "" {
				resolved = append(resolved, rest)
			}
		default:
			resolved = append(resolved, seg)
		}
	}
	if len(resolved) == 0 {
		return "/", "^/$", nil, false
	}
	return buildRoutePattern(strings.Join(resolved, "/"))
}
