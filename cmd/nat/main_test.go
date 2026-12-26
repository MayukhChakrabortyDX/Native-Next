package main

import "testing"

func TestParseCompileArgs(t *testing.T) {
	opts, err := parseCompileArgs([]string{"./app", "-o", "./dist", "--no-link", "--verbose"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if opts.dir != "./app" || opts.outDir != "./dist" || !opts.noLink || !opts.verbose {
		t.Fatalf("unexpected opts: %+v", opts)
	}
	if _, err := parseCompileArgs([]string{"--bogus"}); err == nil {
		t.Fatal("expected error for unknown compile flag")
	}
}

func TestParseStartArgs(t *testing.T) {
	dir, port, rt, err := parseStartArgs([]string{"./app"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if dir != "./app" || port != 3000 || rt != "node" {
		t.Fatalf("got (%q, %d, %q), want (./app, 3000, node)", dir, port, rt)
	}

	dir, port, rt, err = parseStartArgs([]string{"./app", "-p", "4100", "--rt", "bun"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if dir != "./app" || port != 4100 || rt != "bun" {
		t.Fatalf("got (%q, %d, %q), want (./app, 4100, bun)", dir, port, rt)
	}

	dir, port, rt, err = parseStartArgs([]string{"--rt=deno", "--port=4200", "./dist"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if dir != "./dist" || port != 4200 || rt != "deno" {
		t.Fatalf("got (%q, %d, %q), want (./dist, 4200, deno)", dir, port, rt)
	}

	if _, _, _, err = parseStartArgs([]string{"--rt", "python"}); err == nil {
		t.Fatal("expected error for invalid --rt value")
	}
}

func TestParseDevArgs(t *testing.T) {
	dir, port, err := parseDevArgs([]string{"./app", "-p", "3005"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if dir != "./app" || port != 3005 {
		t.Fatalf("got (%q, %d), want (./app, 3005)", dir, port)
	}
}
