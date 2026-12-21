#!/usr/bin/env node
/**
 * Native Next (ncc) — Standardised Benchmark Harness
 *
 * Reproducibly benchmarks `next build` vs. `ncc compile` across open-source
 * Next.js 16 + React 19 App Router repositories.
 *
 * Usage:
 *   node scripts/benchmark.mjs                # benchmark already-cloned repos in tests/ + website/
 *   node scripts/benchmark.mjs --setup        # shallow-clone & install missing repos first
 *   node scripts/benchmark.mjs --only=name    # run a single target by name
 */

import { execFileSync, spawnSync } from "node:child_process";
import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { extname, join, resolve } from "node:path";
import os from "node:os";
import { gzipSync } from "node:zlib";

const ROOT = resolve(import.meta.dirname, "..");
const TESTS_DIR = join(ROOT, "tests");
const NCC_BIN = join(ROOT, process.platform === "win32" ? "ncc.exe" : "ncc");
const NPM_CMD = process.platform === "win32" ? "npm.cmd" : "npm";
const NPX_CMD = process.platform === "win32" ? "npx.cmd" : "npx";

const TARGETS = [
  {
    name: "website",
    label: "Native Next Marketing Site",
    repo: "(local) website/",
    dir: join(ROOT, "website"),
    cloneUrl: null,
  },
  {
    name: "next-shadcn-admin-dashboard",
    label: "arhamkhnz/next-shadcn-admin-dashboard",
    repo: "https://github.com/arhamkhnz/next-shadcn-admin-dashboard",
    dir: join(TESTS_DIR, "next-shadcn-admin-dashboard"),
    cloneUrl: "https://github.com/arhamkhnz/next-shadcn-admin-dashboard.git",
  },
  {
    name: "free-nextjs-admin-dashboard",
    label: "TailAdmin/free-nextjs-admin-dashboard",
    repo: "https://github.com/TailAdmin/free-nextjs-admin-dashboard",
    dir: join(TESTS_DIR, "free-nextjs-admin-dashboard"),
    cloneUrl: "https://github.com/TailAdmin/free-nextjs-admin-dashboard.git",
  },
  {
    name: "next-shadcn-dashboard-starter",
    label: "Kiranism/next-shadcn-dashboard-starter",
    repo: "https://github.com/Kiranism/next-shadcn-dashboard-starter",
    dir: join(TESTS_DIR, "next-shadcn-dashboard-starter"),
    cloneUrl: "https://github.com/Kiranism/next-shadcn-dashboard-starter.git",
  },
  {
    name: "next16-commerce",
    label: "aurorascharff/next16-commerce",
    repo: "https://github.com/aurorascharff/next16-commerce",
    dir: join(TESTS_DIR, "next16-commerce"),
    cloneUrl: "https://github.com/aurorascharff/next16-commerce.git",
  },
];

const args = process.argv.slice(2);
const doSetup = args.includes("--setup");
const onlyArg = args.find((a) => a.startsWith("--only="))?.slice("--only=".length);

function walkFiles(dir, out = []) {
  if (!existsSync(dir)) return out;
  for (const ent of readdirSync(dir, { withFileTypes: true })) {
    if (ent.name === "node_modules" || ent.name === ".git" || ent.name === ".next" || ent.name === "fast_build") {
      continue;
    }
    const full = join(dir, ent.name);
    if (ent.isDirectory()) walkFiles(full, out);
    else out.push(full);
  }
  return out;
}

function measureStaticDir(dir) {
  const stats = {
    jsCount: 0,
    jsRawBytes: 0,
    jsGzipBytes: 0,
    cssCount: 0,
    cssRawBytes: 0,
    cssGzipBytes: 0,
    fontCount: 0,
    fontRawBytes: 0,
  };
  if (!existsSync(dir)) return stats;
  const walkAll = (d) => {
    for (const ent of readdirSync(d, { withFileTypes: true })) {
      const full = join(d, ent.name);
      if (ent.isDirectory()) walkAll(full);
      else {
        const ext = extname(full).toLowerCase();
        const buf = readFileSync(full);
        if (ext === ".js" || ext === ".mjs") {
          stats.jsCount++;
          stats.jsRawBytes += buf.length;
          stats.jsGzipBytes += gzipSync(buf).length;
        } else if (ext === ".css") {
          stats.cssCount++;
          stats.cssRawBytes += buf.length;
          stats.cssGzipBytes += gzipSync(buf).length;
        } else if (ext === ".woff2" || ext === ".woff" || ext === ".ttf") {
          stats.fontCount++;
          stats.fontRawBytes += buf.length;
        }
      }
    }
  };
  walkAll(dir);
  return stats;
}

function readMeta(dir) {
  const pkgPath = join(dir, "package.json");
  const pkg = existsSync(pkgPath) ? JSON.parse(readFileSync(pkgPath, "utf8")) : {};
  const deps = { ...(pkg.dependencies || {}), ...(pkg.devDependencies || {}) };
  let sha = "local";
  try {
    sha = execFileSync("git", ["rev-parse", "--short", "HEAD"], { cwd: dir, encoding: "utf8" }).trim();
  } catch {}
  const tsFiles = walkFiles(dir).filter((f) => /\.(ts|tsx)$/i.test(f) && !f.endsWith(".d.ts")).length;
  return {
    nextVersion: deps.next || "unknown",
    reactVersion: deps.react || "unknown",
    commit: sha,
    tsFiles,
  };
}

function runTimed(cmd, cmdArgs, cwd) {
  const start = performance.now();
  const res = spawnSync(cmd, cmdArgs, {
    cwd,
    encoding: "utf8",
    shell: process.platform === "win32" && /\.(cmd|bat)$/i.test(cmd),
    timeout: 240_000,
    maxBuffer: 32 * 1024 * 1024,
    env: { ...process.env, CI: "1", NEXT_TELEMETRY_DISABLED: "1" },
  });
  const ms = Math.round(performance.now() - start);
  const combined = `${res.stdout || ""}\n${res.stderr || ""}`.trim();
  const lastLines = combined.split(/\r?\n/).filter(Boolean).slice(-8).join("\n");
  return {
    ok: res.status === 0,
    exitCode: res.status ?? -1,
    ms,
    tail: lastLines,
  };
}

function fmtKB(bytes) {
  return (bytes / 1024).toFixed(1) + " KB";
}

function fmtSec(ms) {
  return (ms / 1000).toFixed(2) + "s";
}

function main() {
  if (!existsSync(NCC_BIN)) {
    console.error(`ncc binary not found at ${NCC_BIN}. Run: go build -o ncc.exe ./cmd/ncc`);
    process.exit(1);
  }
  mkdirSync(TESTS_DIR, { recursive: true });

  const selected = onlyArg ? TARGETS.filter((t) => t.name === onlyArg) : TARGETS;
  const results = [];

  for (const t of selected) {
    if (!existsSync(t.dir)) {
      if (doSetup && t.cloneUrl) {
        console.log(`[setup] Cloning ${t.label}...`);
        execFileSync("git", ["clone", "--depth", "1", t.cloneUrl, t.dir], { stdio: "inherit" });
        if (existsSync(join(t.dir, "package-lock.json"))) {
          execFileSync(NPM_CMD, ["ci", "--ignore-scripts"], { cwd: t.dir, stdio: "inherit", shell: true });
        } else {
          execFileSync(NPM_CMD, ["install", "--legacy-peer-deps", "--ignore-scripts"], { cwd: t.dir, stdio: "inherit", shell: true });
        }
        if (existsSync(join(t.dir, "prisma", "schema.prisma"))) {
          console.log(`[setup] Generating Prisma client for ${t.label}...`);
          execFileSync(NPX_CMD, ["prisma", "generate"], { cwd: t.dir, stdio: "inherit", shell: true });
        }
      } else {
        console.log(`[skip] ${t.name} not found at ${t.dir} (run with --setup to clone)`);
        continue;
      }
    }

    const meta = readMeta(t.dir);
    console.log(`\n=== Benchmarking ${t.label} (${meta.tsFiles} TS/TSX, next ${meta.nextVersion}, react ${meta.reactVersion}) ===`);

    // 1. Clean Next.js build
    rmSync(join(t.dir, ".next"), { recursive: true, force: true });
    console.log("  -> next build ...");
    const nextRun = runTimed(NPX_CMD, ["next", "build"], t.dir);
    const nextStatic = nextRun.ok ? measureStaticDir(join(t.dir, ".next", "static")) : null;
    console.log(`     next build: exit=${nextRun.exitCode} in ${fmtSec(nextRun.ms)}${nextStatic ? ` | js=${fmtKB(nextStatic.jsRawBytes)} (${fmtKB(nextStatic.jsGzipBytes)} gz, ${nextStatic.jsCount} files)` : ""}`);

    // 2. Clean Native Next (ncc) build
    const nccOut = join(t.dir, "fast_build");
    rmSync(nccOut, { recursive: true, force: true });
    console.log("  -> ncc compile ...");
    const nccRun = runTimed(NCC_BIN, ["compile", t.dir, "-o", nccOut], ROOT);
    const nccStatic = nccRun.ok ? measureStaticDir(join(nccOut, "static")) : null;
    console.log(`     ncc compile: exit=${nccRun.exitCode} in ${fmtSec(nccRun.ms)}${nccStatic ? ` | js=${fmtKB(nccStatic.jsRawBytes)} (${fmtKB(nccStatic.jsGzipBytes)} gz, ${nccStatic.jsCount} files)` : ""}`);

    results.push({
      name: t.name,
      label: t.label,
      repo: t.repo,
      meta,
      next: { ...nextRun, static: nextStatic },
      ncc: { ...nccRun, static: nccStatic },
    });
  }

  const envInfo = {
    generatedAt: new Date().toISOString(),
    platform: `${os.platform()} ${os.arch()}`,
    cpu: os.cpus()[0]?.model || "unknown",
    cpuCores: os.cpus().length,
    nodeVersion: process.version,
    goVersion: (() => {
      try {
        return execFileSync("go", ["version"], { encoding: "utf8" }).trim();
      } catch {
        return "unknown";
      }
    })(),
  };

  const jsonPath = join(ROOT, "benchmarks.json");
  writeFileSync(jsonPath, JSON.stringify({ env: envInfo, results }, null, 2) + "\n", "utf8");

  // Emit standardised BENCHMARKS.md
  const md = [];
  md.push("# Native Next (`ncc`) — Standardised Benchmarks");
  md.push("");
  md.push("Reproducible `next build` vs. `ncc compile` comparison across open-source **Next.js 16 + React 19** App Router applications.");
  md.push("");
  md.push("## Environment & Reproduction");
  md.push("");
  md.push(`- **Generated:** \`${envInfo.generatedAt}\``);
  md.push(`- **Machine:** ${envInfo.cpu} (${envInfo.cpuCores} cores) · \`${envInfo.platform}\``);
  md.push(`- **Runtimes:** Node \`${envInfo.nodeVersion}\` · \`${envInfo.goVersion}\``);
  md.push("- **Methodology:** Cold output directories (`.next/` and `fast_build/` deleted before each run); `NEXT_TELEMETRY_DISABLED=1`; static JS/CSS/font sizes measured recursively on `.next/static` vs. `fast_build/static` (raw + `zlib.gzipSync`).");
  md.push("");
  md.push("```bash");
  md.push("go build -o ncc.exe ./cmd/ncc");
  md.push("node scripts/benchmark.mjs --setup");
  md.push("```");
  md.push("");
  md.push("## Results");
  md.push("");
  md.push("| Project | Stack | Files | `next build` | `ncc compile` | Speedup | Next JS (raw / gz) | `ncc` JS (raw / gz) | JS Reduction |");
  md.push("|---|---|---:|---:|---:|---:|---:|---:|---:|");

  for (const r of results) {
    const stack = `Next ${r.meta.nextVersion} / React ${r.meta.reactVersion}`;
    const nextTime = r.next.ok ? fmtSec(r.next.ms) : `FAIL (${fmtSec(r.next.ms)})`;
    const nccTime = r.ncc.ok ? fmtSec(r.ncc.ms) : `FAIL (${fmtSec(r.ncc.ms)})`;
    const speedup = r.next.ok && r.ncc.ok ? `${(r.next.ms / r.ncc.ms).toFixed(1)}×` : "—";
    const nextJS = r.next.static ? `${fmtKB(r.next.static.jsRawBytes)} / ${fmtKB(r.next.static.jsGzipBytes)}` : "—";
    const nccJS = r.ncc.static ? `${fmtKB(r.ncc.static.jsRawBytes)} / ${fmtKB(r.ncc.static.jsGzipBytes)}` : "—";
    const jsRed =
      r.next.static && r.ncc.static && r.next.static.jsRawBytes > 0
        ? `${(((r.next.static.jsRawBytes - r.ncc.static.jsRawBytes) / r.next.static.jsRawBytes) * 100).toFixed(1)}%`
        : "—";
    md.push(
      `| **${r.label}** (\`${r.meta.commit}\`) | ${stack} | ${r.meta.tsFiles} | ${nextTime} | ${nccTime} | **${speedup}** | ${nextJS} | ${nccJS} | **${jsRed}** |`
    );
  }

  md.push("");
  md.push("## Per-Project Details & Diagnostics");
  md.push("");
  for (const r of results) {
    md.push(`### ${r.label}`);
    md.push(`- **Repo:** ${r.repo} (\`${r.meta.commit}\`) · **TS/TSX files:** ${r.meta.tsFiles}`);
    md.push(`- **Next.js:** ${r.next.ok ? `PASS in ${fmtSec(r.next.ms)}` : `FAIL (exit ${r.next.exitCode}) in ${fmtSec(r.next.ms)}`}`);
    if (r.next.static) {
      md.push(
        `  - JS: \`${fmtKB(r.next.static.jsRawBytes)}\` raw / \`${fmtKB(r.next.static.jsGzipBytes)}\` gz (${r.next.static.jsCount} files) · CSS: \`${fmtKB(r.next.static.cssRawBytes)}\` raw / \`${fmtKB(r.next.static.cssGzipBytes)}\` gz (${r.next.static.cssCount} files) · Fonts: ${r.next.static.fontCount} (${fmtKB(r.next.static.fontRawBytes)})`
      );
    } else if (r.next.tail) {
      md.push("  ```text\n" + r.next.tail + "\n  ```");
    }
    md.push(`- **Native Next (\`ncc\`):** ${r.ncc.ok ? `PASS in ${fmtSec(r.ncc.ms)}` : `FAIL (exit ${r.ncc.exitCode}) in ${fmtSec(r.ncc.ms)}`}`);
    if (r.ncc.static) {
      md.push(
        `  - JS: \`${fmtKB(r.ncc.static.jsRawBytes)}\` raw / \`${fmtKB(r.ncc.static.jsGzipBytes)}\` gz (${r.ncc.static.jsCount} files) · CSS: \`${fmtKB(r.ncc.static.cssRawBytes)}\` raw / \`${fmtKB(r.ncc.static.cssGzipBytes)}\` gz (${r.ncc.static.cssCount} files) · Fonts: ${r.ncc.static.fontCount} (${fmtKB(r.ncc.static.fontRawBytes)})`
      );
    } else if (r.ncc.tail) {
      md.push("  ```text\n" + r.ncc.tail + "\n  ```");
    }
    md.push("");
  }

  const mdPath = join(ROOT, "BENCHMARKS.md");
  writeFileSync(mdPath, md.join("\n"), "utf8");
  console.log(`\nWrote ${mdPath} and ${jsonPath}`);
}

main();
