package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/mayukh/native-next/internal/build"
	"github.com/mayukh/native-next/internal/dev"
	nccerr "github.com/mayukh/native-next/internal/errors"
	"github.com/mayukh/native-next/internal/progress"
)

// Injected at build time via -ldflags "-X main.version=... -X main.commit=... -X main.buildDate=..."
var (
	version   = "0.1.0"
	commit    = "dev"
	buildDate = ""
)

func main() {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintln(os.Stderr, nccerr.FromPanic(r).Error())
			if os.Getenv("NAT_VERBOSE") == "1" || os.Getenv("NCC_VERBOSE") == "1" {
				debug.PrintStack()
			}
			os.Exit(1)
		}
	}()

	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "compile":
		opts, err := parseCompileArgs(os.Args[2:])
		if err != nil {
			fmt.Fprintf(os.Stderr, "nat compile: %v\n", err)
			os.Exit(1)
		}
		if opts.noLink {
			_ = os.Setenv("NAT_NO_LINK", "1")
		}
		if opts.verbose {
			_ = os.Setenv("NAT_VERBOSE", "1")
		}
		rep := progress.New(os.Stderr)
		stats, err := build.CompileWithOptions(build.CompileOptions{
			ProjectDir: opts.dir,
			OutDir:     opts.outDir,
			Progress:   rep,
		})
		rep.Stop()
		if stats != nil {
			for _, d := range stats.Diagnostics {
				fmt.Fprintln(os.Stderr, d.String())
			}
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "nat: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("nat compiled in %s -> %s\n", stats.Duration.Round(1000000), stats.OutputDir)
		fmt.Printf("  routes: %d | api: %d | actions: %d | css-mod: %d | files: %d | templates: %d | coalesced: %d | signals: %d | deps: %d pure / %d compat\n",
			stats.Routes, stats.APIRoutes, stats.Actions, stats.CSSModules, stats.CompiledFile, stats.Templates, stats.Coalesced, stats.Signals, stats.PureDeps, stats.CompatDeps)
		fmt.Printf("  js: %.2f KB | css: %.2f KB (ready for: vercel deploy --prebuilt)\n",
			float64(stats.JSBytes)/1024.0, float64(stats.CSSBytes)/1024.0)

	case "start":
		dir, port, rt, err := parseStartArgs(os.Args[2:])
		if err != nil {
			fmt.Fprintf(os.Stderr, "nat start: %v\n", err)
			os.Exit(1)
		}
		if err := dev.ServeStaticWithRuntime(dir, port, rt); err != nil {
			fmt.Fprintf(os.Stderr, "nat start: %v\n", err)
			os.Exit(1)
		}

	case "dev":
		dir, port, err := parseDevArgs(os.Args[2:])
		if err != nil {
			fmt.Fprintf(os.Stderr, "nat dev: %v\n", err)
			os.Exit(1)
		}
		if err := dev.Server(dir, port); err != nil {
			fmt.Fprintf(os.Stderr, "nat dev: %v\n", err)
			os.Exit(1)
		}

	case "version", "-v", "--version":
		if buildDate != "" {
			fmt.Printf("nat v%s (%s, %s) — Platform %s\n", strings.TrimPrefix(version, "v"), commit, buildDate, platformLabel())
		} else {
			fmt.Printf("nat v%s (%s) — Platform %s\n", strings.TrimPrefix(version, "v"), commit, platformLabel())
		}
		fmt.Println("A Bliss Product · https://native-next.vercel.app")

	case "help", "-h", "--help":
		printUsage()

	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

type compileCLIOpts struct {
	dir     string
	outDir  string
	noLink  bool
	verbose bool
}

func parseCompileArgs(args []string) (compileCLIOpts, error) {
	opts := compileCLIOpts{dir: "."}
	var positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-o" || a == "--out":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("flag %s requires a directory path", a)
			}
			opts.outDir = args[i+1]
			i++
		case strings.HasPrefix(a, "-o="):
			opts.outDir = a[3:]
		case strings.HasPrefix(a, "--out="):
			opts.outDir = a[6:]
		case a == "--no-link":
			opts.noLink = true
		case a == "--verbose" || a == "-v":
			opts.verbose = true
		case strings.HasPrefix(a, "-"):
			return opts, fmt.Errorf("unknown flag %q", a)
		default:
			positional = append(positional, a)
		}
	}
	if len(positional) >= 1 {
		opts.dir = positional[0]
	}
	return opts, nil
}

func parseStartArgs(args []string) (dir string, port int, rt string, err error) {
	dir = "."
	port = 3000
	rt = "node"
	var positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-p" || a == "--port":
			if i+1 >= len(args) {
				return "", 0, "", fmt.Errorf("flag %s requires a port number", a)
			}
			p, convErr := strconv.Atoi(args[i+1])
			if convErr != nil || p <= 0 {
				return "", 0, "", fmt.Errorf("invalid port %q", args[i+1])
			}
			port = p
			i++
		case strings.HasPrefix(a, "-p="):
			p, convErr := strconv.Atoi(a[3:])
			if convErr != nil || p <= 0 {
				return "", 0, "", fmt.Errorf("invalid port %q", a[3:])
			}
			port = p
		case strings.HasPrefix(a, "--port="):
			p, convErr := strconv.Atoi(a[7:])
			if convErr != nil || p <= 0 {
				return "", 0, "", fmt.Errorf("invalid port %q", a[7:])
			}
			port = p
		case a == "--rt":
			if i+1 >= len(args) {
				return "", 0, "", fmt.Errorf("flag --rt requires a runtime (node, bun, or deno)")
			}
			v, rtErr := dev.ValidateRuntime(args[i+1])
			if rtErr != nil {
				return "", 0, "", rtErr
			}
			if v != "" {
				rt = v
			}
			i++
		case strings.HasPrefix(a, "--rt="):
			v, rtErr := dev.ValidateRuntime(a[5:])
			if rtErr != nil {
				return "", 0, "", rtErr
			}
			if v != "" {
				rt = v
			}
		case a == "-o" || a == "--out" || a == "-d" || a == "--dir":
			if i+1 >= len(args) {
				return "", 0, "", fmt.Errorf("flag %s requires a directory path", a)
			}
			dir = args[i+1]
			i++
		case strings.HasPrefix(a, "-"):
			return "", 0, "", fmt.Errorf("unknown flag %q", a)
		default:
			positional = append(positional, a)
		}
	}
	if len(positional) >= 1 {
		dir = positional[0]
	}
	if len(positional) >= 2 {
		if p, convErr := strconv.Atoi(positional[1]); convErr == nil && p > 0 {
			port = p
		}
	}
	return dir, port, rt, nil
}

func parseDevArgs(args []string) (dir string, port int, err error) {
	dir = "."
	port = 3000
	var positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-p" || a == "--port":
			if i+1 >= len(args) {
				return "", 0, fmt.Errorf("flag %s requires a port number", a)
			}
			p, convErr := strconv.Atoi(args[i+1])
			if convErr != nil || p <= 0 {
				return "", 0, fmt.Errorf("invalid port %q", args[i+1])
			}
			port = p
			i++
		case strings.HasPrefix(a, "-p="):
			p, convErr := strconv.Atoi(a[3:])
			if convErr != nil || p <= 0 {
				return "", 0, fmt.Errorf("invalid port %q", a[3:])
			}
			port = p
		case strings.HasPrefix(a, "--port="):
			p, convErr := strconv.Atoi(a[7:])
			if convErr != nil || p <= 0 {
				return "", 0, fmt.Errorf("invalid port %q", a[7:])
			}
			port = p
		case strings.HasPrefix(a, "-"):
			return "", 0, fmt.Errorf("unknown flag %q", a)
		default:
			positional = append(positional, a)
		}
	}
	if len(positional) >= 1 {
		dir = positional[0]
	}
	if len(positional) >= 2 {
		if p, convErr := strconv.Atoi(positional[1]); convErr == nil && p > 0 {
			port = p
		}
	}
	return dir, port, nil
}

func platformLabel() string {
	osName := runtime.GOOS
	switch runtime.GOOS {
	case "windows":
		osName = "Windows"
	case "darwin":
		osName = "macOS"
	case "linux":
		osName = "Linux"
	}
	return fmt.Sprintf("%s (%s)", osName, runtime.GOARCH)
}

func printUsage() {
	fmt.Printf("Native Next Compiler (nat v%s) — Platform %s\n", strings.TrimPrefix(version, "v"), platformLabel())
	fmt.Println("A Bliss Product · https://native-next.vercel.app")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("  nat compile [dir] [flags]   Compile project to Vercel Build Output API v3")
	fmt.Println("  nat start   [dir] [flags]   Serve compiled output with persistent server runtime")
	fmt.Println("  nat dev     [dir] [flags]   Start local dev server with auto-rebuild + live reload")
	fmt.Println("  nat version                 Print compiler version and commit")
	fmt.Println()
	fmt.Println("Compile Flags:")
	fmt.Println("  -o, --out <dir>             Output directory (default: <dir>/.vercel/output)")
	fmt.Println("      --no-link               Disable whole-program compilation-unit chunk linker")
	fmt.Println("  -v, --verbose               Print chunk linker and stage diagnostics")
	fmt.Println()
	fmt.Println("Start Flags:")
	fmt.Println("  -p, --port <port>           HTTP port to bind (default: 3000)")
	fmt.Println("      --rt <node|bun|deno>    Server function runtime (default: node)")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  nat compile ./my-app")
	fmt.Println("  nat start   ./my-app --port 3000 --rt bun")
	fmt.Println("  nat dev     ./my-app -p 3000")
}
