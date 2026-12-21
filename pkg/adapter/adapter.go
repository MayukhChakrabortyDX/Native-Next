// Package adapter defines the standardized, stateless I/O contracts connecting
// Native Next's 4 isolated compiler layers:
//
//	ProjectInput -> [understand] -> UnderstandingOutput
//	             -> [transform]  -> TransformOutput
//	             -> [construct]  -> ConstructOutput
//	             -> [bundle]     -> BundleOutput
//
// No layer may import another layer. Layers communicate ONLY through these types.
package adapter

import "time"

// Adapter is the generic stateless I/O contract implemented by every layer module.
type Adapter[In any, Out any] interface {
	Name() string
	Run(in In) (Out, error)
}

// --- Stage 0 -> Stage 1 (Understand) ---

// ProjectInput is the raw entrypoint pushed into the Understanding layer.
type ProjectInput struct {
	ProjectDir string
}

// RouteSpec describes a normalized App Router route passed across layers.
type RouteSpec struct {
	URLPath       string
	Regex         string
	ParamNames    []string
	PageFile      string
	Layouts       []string
	Templates     []string
	Loading       string
	ErrorFile     string
	ParallelSlots map[string]string
	Title         string
	IsDynamic     bool
	IsIntercept   bool
}

// APIRouteSpec describes an App Router route handler (`route.{ts,js}`).
type APIRouteSpec struct {
	URLPath string
	Regex   string
	File    string
}

// RouteRuleSpec is a Vercel Build Output API v3 routing rule.
type RouteRuleSpec struct {
	Src     string
	Dest    string
	Headers map[string]string
	Handle  string
	Status  int
}

// NextConfigSpec carries parsed `next.config.*` settings across adapters.
type NextConfigSpec struct {
	BasePath       string
	TrailingSlash  bool
	Images         bool
	Redirects      []RouteRuleSpec
	Rewrites       []RouteRuleSpec
	Headers        []RouteRuleSpec
	ResolveAliases map[string]string
}

// ModuleSpec represents one parsed source file (without leaking parser internals).
type ModuleSpec struct {
	Path      string
	RelPath   string
	Raw       string
	Directive string // "use client" | "use server" | ""
	Title     string
	Desc      string
}

// ClientExportSpec records the default and named value exports of a `"use client"` boundary module.
type ClientExportSpec struct {
	HasDefault bool
	Named      []string
}

// LocalFontSrcSpec describes one font asset file inside a `next/font/local` declaration.
type LocalFontSrcSpec struct {
	AbsPath string
	Weight  string
	Style   string
}

// LocalFontSpec describes a `next/font/local` declaration passed across layers.
type LocalFontSpec struct {
	SourceFile         string
	Src                []LocalFontSrcSpec
	Variable           string
	Display            string
	Preload            bool
	Fallback           []string
	AdjustFontFallback string
}

// RSCRouteSpec describes a dynamic Server Component route bundled as a server function.
type RSCRouteSpec struct {
	ID         string
	URLPath    string
	Regex      string
	ParamNames []string
	PageFile      string
	Layouts       []string
	ParallelSlots map[string]string
	Title         string
}

// UnderstandingOutput is the standardized output of Layer 1 (Understand)
// and the sole input accepted by Layer 2 (Transform).
type UnderstandingOutput struct {
	ProjectDir       string
	AppDir           string
	ScanRoot         string
	PublicDir        string
	RootLayout       string
	NotFoundFile     string
	ForbiddenFile    string
	UnauthorizedFile string
	GlobalError      string
	MiddlewareFile   string
	GlobalCSS        []string
	MetadataFiles    []string
	CSSFiles         []string
	CSSModules       []string
	LocalFonts       []LocalFontSpec
	Routes           []RouteSpec
	APIRoutes        []APIRouteSpec
	NextConfig       NextConfigSpec
	Modules          []ModuleSpec
	ClientBoundaries    map[string]bool
	ServerClientEntries map[string]bool
	ServerClientExports map[string][]string
	ClientExports       map[string]ClientExportSpec
	ServerRoutes     map[string]bool
	PureDeps         int
	CompatDeps       int
}

// --- Stage 2 (Transform) ---

// DiagnosticSpec is a standardized compiler warning or error.
type DiagnosticSpec struct {
	Code     string
	Severity string
	File     string
	Line     int
	Message  string
}

// TransformedModuleSpec is a lowered JS module emitted by Layer 2.
type TransformedModuleSpec struct {
	OrigPath string
	RelJS    string
	Code     string
}

// TransformedCSSSpec is a scoped CSS Module emitted by Layer 2.
type TransformedCSSSpec struct {
	OrigPath  string
	RelPath   string
	ScopedCSS string
	JSModule  string
}

// StaticHTMLSpec is a pre-rendered SSG HTML page with hydration markers.
type StaticHTMLSpec struct {
	RelFile   string
	RoutePath string
	BodyHTML  string
}

// ServerActionSpec describes a `'use server'` RPC function emitted by Layer 2.
type ServerActionSpec struct {
	ID         string
	Name       string
	SourceFile string
}

// TransformOutput is the standardized output of Layer 2 (Transform)
// and the sole input accepted by Layer 3 (Construct).
type TransformOutput struct {
	// Carried-forward project metadata needed downstream (no Layer 1 reference)
	ProjectDir     string
	AppDir         string
	ScanRoot       string
	PublicDir      string
	NotFoundFile     string
	ForbiddenFile    string
	UnauthorizedFile string
	MiddlewareFile   string
	GlobalCSS      []string
	MetadataFiles  []string
	CSSFiles       []string
	LocalFonts     []LocalFontSpec
	Routes           []RouteSpec
	APIRoutes        []APIRouteSpec
	NextConfig       NextConfigSpec
	ClientBoundaries    map[string]bool
	ServerClientEntries map[string]bool
	ServerClientExports map[string][]string
	ClientExports       map[string]ClientExportSpec
	ServerRoutes     map[string]bool
	PureDeps         int
	CompatDeps       int

	// Transformed artifacts
	Modules     []TransformedModuleSpec
	CSS         []TransformedCSSSpec
	StaticHTML  []StaticHTMLSpec
	Actions     []ServerActionSpec
	Diagnostics []DiagnosticSpec
	RootTitle   string
	RootDesc    string
	RootLayout  string
	Templates   int
	Coalesced   int
	Signals     int
}

// --- Stage 3 (Construct) ---

// ConstructOutput is the standardized output of Layer 3 (Construct)
// and the sole input accepted by Layer 4 (Bundle).
type ConstructOutput struct {
	ProjectDir     string
	ScanRoot       string
	OutDir         string
	StaticDir      string
	NNDir          string
	StageDir       string
	StageRoot      string
	EntryPath      string
	RuntimePath    string
	ShimsPath      string
	ReactCompat    string
	JSXRuntimePath   string
	NextServerPath   string
	RSCServerPath    string
	ClientBoundaries    map[string]bool
	ServerClientEntries map[string]bool
	ServerClientExports map[string][]string
	ClientExports       map[string]ClientExportSpec
	ServerRoutes     map[string]bool
	LocalFonts       []LocalFontSpec
	IslandIDs        map[string]string
	RSCRoutes        []RSCRouteSpec
	RouteSpecs       []RouteSpec
	MiddlewareFile   string
	MetadataFiles  []string
	APIRoutes      []APIRouteSpec
	Actions        []ServerActionSpec
	StaticHTML     []StaticHTMLSpec
	NextConfig     NextConfigSpec
	RootTitle      string
	RootDesc       string

	// Build telemetry carried to final output
	Routes       int
	CSSModules   int
	CompiledFile int
	Templates    int
	Coalesced    int
	Signals      int
	PureDeps     int
	CompatDeps   int
	Diagnostics  []DiagnosticSpec
}

// --- Stage 4 (Bundle) ---

// BundleOutput is the final standardized output of Layer 4 (Bundle).
type BundleOutput struct {
	ProjectDir   string
	OutputDir    string
	Routes       int
	APIRoutes    int
	Actions      int
	CSSModules   int
	CompiledFile int
	Templates    int
	Coalesced    int
	Signals      int
	PureDeps     int
	CompatDeps   int
	JSBytes      int64
	CSSBytes     int64
	Diagnostics  []DiagnosticSpec
	Duration     time.Duration
}
