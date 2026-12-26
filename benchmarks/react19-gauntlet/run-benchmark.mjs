#!/usr/bin/env node
/**
 * React 19 All-20-Primitives Adversarial Gauntlet — 3-Way Reproducible Benchmark
 *
 * Compares IDENTICAL un-memoized React 19 source (`src/GauntletApp.tsx`) across:
 *   1. Classic React 19 (Vite production build)
 *   2. React 19 + React Compiler (`babel-plugin-react-compiler`)
 *   3. Native Next (`nat` Bitmask AOT)
 *
 * Exercises ALL 19 React 19 hooks + `use(Context | Promise)` across ~420 live components
 * and verifies 100% 3-way DOM/state/cleanup parity plus forced-GC memory profiling.
 *
 * Usage:
 *   node run-benchmark.mjs              # Full build + 3-run median benchmark
 *   node run-benchmark.mjs --runs=1     # Single run (faster smoke check)
 *   node run-benchmark.mjs --skip-build # Reuse existing builds
 */

import { execSync, spawn } from "node:child_process";
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import zlib from "node:zlib";

const BENCH_DIR = import.meta.dirname;
const ROOT = path.resolve(BENCH_DIR, "..", "..");
const NAT_BIN = process.env.NAT_BIN || path.join(ROOT, process.platform === "win32" ? "nat.exe" : "nat");
const SKIP_BUILD = process.argv.includes("--skip-build");
const RUNS_ARG = process.argv.find((a) => a.startsWith("--runs="));
const RUNS = RUNS_ARG ? Math.max(1, parseInt(RUNS_ARG.split("=")[1], 10) || 3) : 3;

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const median = (arr) => {
  const s = [...arr].sort((a, b) => a - b);
  const mid = Math.floor(s.length / 2);
  return s.length % 2 === 0 ? +((s[mid - 1] + s[mid]) / 2).toFixed(2) : +s[mid].toFixed(2);
};

function measureJS(dir) {
  let raw = 0, gzip = 0, files = 0;
  const walk = (d) => {
    if (!existsSync(d)) return;
    for (const name of readdirSync(d)) {
      const p = path.join(d, name);
      const st = statSync(p);
      if (st.isDirectory()) walk(p);
      else if (name.endsWith(".js") || name.endsWith(".mjs")) {
        const buf = readFileSync(p);
        raw += buf.length;
        gzip += zlib.gzipSync(buf, { level: 9 }).length;
        files++;
      }
    }
  };
  walk(dir);
  return { files, rawKB: +(raw / 1024).toFixed(2), gzipKB: +(gzip / 1024).toFixed(2) };
}

function startStaticServer(dir, port) {
  const mime = { ".html": "text/html", ".js": "application/javascript", ".css": "text/css" };
  const srv = http.createServer((req, res) => {
    const clean = (req.url || "/").split("?")[0];
    const rel = clean === "/" ? "index.html" : clean.replace(/^\/+/, "");
    const file = path.join(dir, rel);
    if (existsSync(file)) {
      res.writeHead(200, { "Content-Type": mime[path.extname(file)] || "application/octet-stream" });
      res.end(readFileSync(file));
    } else {
      res.writeHead(404);
      res.end("not found");
    }
  });
  return new Promise((resolve) => srv.listen(port, "127.0.0.1", () => resolve(srv)));
}

function findChrome() {
  const candidates = [
    process.env.CHROME_PATH,
    "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe",
    "C:\\Program Files (x86)\\Google\\Chrome\\Application\\chrome.exe",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
    "/usr/bin/google-chrome",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
  ].filter(Boolean);
  for (const c of candidates) if (existsSync(c)) return c;
  throw new Error("Chrome/Chromium not found. Set CHROME_PATH env var.");
}

function killTree(child) {
  if (!child || child.killed) return;
  try {
    if (process.platform === "win32") spawn("taskkill", ["/pid", String(child.pid), "/T", "/F"], { stdio: "ignore" });
    else process.kill(-child.pid, "SIGKILL");
  } catch {}
}

class CDP {
  constructor(url) { this.url = url; this.id = 0; this.pending = new Map(); }
  async connect() {
    this.ws = new WebSocket(this.url);
    await new Promise((res, rej) => { this.ws.addEventListener("open", res); this.ws.addEventListener("error", rej); });
    this.ws.addEventListener("message", (ev) => {
      const m = JSON.parse(ev.data);
      if (m.id && this.pending.has(m.id)) {
        const { res, rej } = this.pending.get(m.id);
        this.pending.delete(m.id);
        m.error ? rej(m.error) : res(m.result);
      } else if (m.method === "Runtime.exceptionThrown") {
        console.error("  [Browser Exception]", m.params?.exceptionDetails?.exception?.description || m.params?.exceptionDetails?.text);
      }
    });
  }
  send(method, params = {}) {
    const id = ++this.id;
    return new Promise((res, rej) => { this.pending.set(id, { res, rej }); this.ws.send(JSON.stringify({ id, method, params })); });
  }
  close() { try { this.ws.close(); } catch {} }
}

async function getMetrics(cdp) {
  const { metrics } = await cdp.send("Performance.getMetrics");
  const m = Object.fromEntries(metrics.map((x) => [x.name, x.value]));
  return {
    scriptMs: +(m.ScriptDuration * 1000).toFixed(2),
    layoutMs: +((m.LayoutDuration + m.RecalcStyleDuration) * 1000).toFixed(2),
    heapMB: +(m.JSHeapUsedSize / (1024 * 1024)).toFixed(2),
    nodes: m.Nodes,
  };
}

async function runSinglePass(debugPort, url) {
  const tab = await (await fetch(`http://127.0.0.1:${debugPort}/json/new?about:blank`, { method: "PUT" })).json();
  const cdp = new CDP(tab.webSocketDebuggerUrl);
  await cdp.connect();
  try {
    await cdp.send("Page.enable");
    await cdp.send("Runtime.enable");
    await cdp.send("Performance.enable");
    await cdp.send("HeapProfiler.enable");
    await cdp.send("Page.navigate", { url });
    await sleep(900);

    const gcMetrics = async () => {
      await cdp.send("HeapProfiler.collectGarbage");
      await sleep(30);
      return getMetrics(cdp);
    };

    const memBaseline = await gcMetrics();

    const evalPhase = async (name, js) => {
      const m0 = await getMetrics(cdp);
      const r = await cdp.send("Runtime.evaluate", { awaitPromise: true, returnByValue: true, expression: js });
      if (r.exceptionDetails) {
        console.error(`[${url}] ${name} EXC:`, r.exceptionDetails.exception?.description || r.exceptionDetails.text);
      }
      const m1 = await getMetrics(cdp);
      const val = r.result?.value || { wallMs: 0, check: "ERR" };
      return {
        name,
        wallMs: val.wallMs,
        scriptMs: +(m1.scriptMs - m0.scriptMs).toFixed(2),
        layoutMs: +(m1.layoutMs - m0.layoutMs).toFixed(2),
        heapMB: m1.heapMB,
        check: String(val.check || "").trim(),
      };
    };

    const phases = [];

    // Phase 0: Initial Mount (~420 components)
    phases.push(await evalPhase("0. Initial Mount (~420 components)", `(async () => {
      const t0 = performance.now();
      document.getElementById("g-toggle-mount").click();
      await new Promise(r => setTimeout(r, 120));
      const wallMs = +(performance.now() - t0).toFixed(2);
      const st = (document.getElementById("g-status")?.textContent || "").trim();
      const styles = document.querySelectorAll("style[data-gauntlet-accent]").length;
      const tickers = document.querySelectorAll("[data-ticker]").length;
      const rows = document.querySelectorAll("[data-row]").length;
      return { wallMs, check: st + "|styles=" + styles + "|tickers=" + tickers + "|rows=" + rows };
    })()`));

    const memMounted = await gcMetrics();

    // Phase 1: High-Frequency Store + Telemetry Storm (500x)
    phases.push(await evalPhase("1. Store + Telemetry Storm (500x)", `(async () => {
      const btn = document.getElementById("g-btn-storm");
      const t0 = performance.now();
      for (let i = 0; i < 500; i++) {
        btn.click();
        await new Promise(r => queueMicrotask(r));
      }
      await new Promise(r => setTimeout(r, 60));
      const wallMs = +(performance.now() - t0).toFixed(2);
      const st = (document.getElementById("g-status")?.textContent || "").trim();
      const t0Text = (document.querySelector("[data-ticker='0']")?.textContent || "").trim();
      const t119Text = (document.querySelector("[data-ticker='119']")?.textContent || "").trim();
      return { wallMs, check: st + "|t0=" + t0Text + "|t119=" + t119Text };
    })()`));

    // Phase 2: Heavy Grid Filter/Sort + Reducer + ImperativeHandle (150x)
    phases.push(await evalPhase("2. Grid/Reducer/Imperative (150x)", `(async () => {
      const btn = document.getElementById("g-btn-grid");
      const t0 = performance.now();
      for (let i = 0; i < 150; i++) {
        btn.click();
        await new Promise(r => queueMicrotask(r));
      }
      await new Promise(r => setTimeout(r, 60));
      const wallMs = +(performance.now() - t0).toFixed(2);
      const st = (document.getElementById("g-status")?.textContent || "").trim();
      const domRows = document.querySelectorAll("[data-row]").length;
      return { wallMs, check: st + "|domRows=" + domRows };
    })()`));

    // Phase 3: Context Fan-Out (80) + useInsertionEffect + useEffectEvent (150x)
    phases.push(await evalPhase("3. Context + Insertion Cascade (150x)", `(async () => {
      const btn = document.getElementById("g-btn-ctx");
      const evBtn = document.getElementById("g-btn-event");
      const t0 = performance.now();
      for (let i = 0; i < 150; i++) {
        btn.click();
        if (i % 3 === 0) evBtn.click();
        await new Promise(r => queueMicrotask(r));
      }
      await new Promise(r => setTimeout(r, 60));
      const wallMs = +(performance.now() - t0).toFixed(2);
      const st = (document.getElementById("g-status")?.textContent || "").trim();
      const styles = document.querySelectorAll("style[data-gauntlet-accent]").length;
      const outer = (document.querySelector("#g-ctx-outer span")?.textContent || "").trim();
      const inner = (document.querySelector("#g-ctx-inner span")?.textContent || "").trim();
      return { wallMs, check: st + "|styles=" + styles + "|o=" + outer + "|i=" + inner + "|ev=" + (window.__gauntlet?.eventSamples || 0) };
    })()`));

    // Phase 4: Concurrent Transitions + Deferred Filtering + Optimistic UI (60x)
    phases.push(await evalPhase("4. Deferred + Transition + Optimistic", `(async () => {
      const deferBtn = document.getElementById("g-btn-defer");
      const t0 = performance.now();
      for (let i = 0; i < 60; i++) {
        deferBtn.click();
        await new Promise(r => queueMicrotask(r));
      }
      await new Promise(r => setTimeout(r, 60));
      const deferredFinal = (document.getElementById("g-deferred-out")?.textContent || "").trim();

      document.getElementById("g-opt-commit").click();
      await new Promise(r => setTimeout(r, 10));
      const optCommitMid = (document.getElementById("g-opt-out")?.textContent || "").trim();
      await new Promise(r => setTimeout(r, 60));
      const optCommitDone = (document.getElementById("g-opt-out")?.textContent || "").trim();

      document.getElementById("g-opt-revert").click();
      await new Promise(r => setTimeout(r, 10));
      const optRevMid = (document.getElementById("g-opt-out")?.textContent || "").trim();
      await new Promise(r => setTimeout(r, 60));
      const optRevDone = (document.getElementById("g-opt-out")?.textContent || "").trim();

      const wallMs = +(performance.now() - t0).toFixed(2);
      return { wallMs, check: [deferredFinal, optCommitMid, optCommitDone, optRevMid, optRevDone].join("|") };
    })()`));

    // Phase 5: Form Actions (useActionState + useFormStatus) + use(Context | Promise)
    phases.push(await evalPhase("5. Form Actions + use(Ctx|Promise)", `(async () => {
      const t0 = performance.now();
      document.getElementById("g-action-submit").click();
      await new Promise(r => setTimeout(r, 8));
      const actMid = (document.getElementById("g-action-out")?.textContent || "").trim();
      const fsMid = (document.getElementById("g-form-status")?.textContent || "").trim();
      await new Promise(r => setTimeout(r, 60));
      document.getElementById("g-action-fifo").click();
      await new Promise(r => setTimeout(r, 100));
      const actFifo = (document.getElementById("g-action-out")?.textContent || "").trim();
      const fsEnd = (document.getElementById("g-form-status")?.textContent || "").trim();

      document.getElementById("g-btn-use-ctx").click();
      await new Promise(r => setTimeout(r, 20));
      const useCtxVal = (document.getElementById("g-use-ctx")?.textContent || "").trim();

      document.getElementById("g-btn-use-ok").click();
      document.getElementById("g-btn-use-err").click();
      await new Promise(r => setTimeout(r, 420));
      const useOkVal = (document.getElementById("g-use-ok")?.textContent || "").trim();
      const useErrVal = (document.getElementById("g-use-err")?.textContent || "").trim();

      const wallMs = +(performance.now() - t0).toFixed(2);
      return { wallMs, check: [actMid, fsMid, actFifo, fsEnd, useCtxVal, useOkVal, useErrVal].join("|") };
    })()`));

    // Phase 5B: React 19.1/19.2 Features (AOT Custom Hooks, Early Returns, <Activity>, flushSync, formAction, RFR, Head Hoisting, Preload, Custom Elements, PureComponent)
    phases.push(await evalPhase("5B. R19.2 Activity/Hooks/EarlyRet/DOM", `(async () => {
      const t0 = performance.now();
      document.getElementById("g-ch-flip").click();
      document.getElementById("g-ch-inc").click();
      await new Promise(r => queueMicrotask(r));
      const chOut = (document.getElementById("g-ch-out")?.textContent || "").trim();

      document.getElementById("g-er-full").click();
      await new Promise(r => queueMicrotask(r));
      document.getElementById("g-er-out").click();
      await new Promise(r => queueMicrotask(r));
      document.getElementById("g-er-hide").click();
      await new Promise(r => queueMicrotask(r));
      document.getElementById("g-er-full").click();
      await new Promise(r => queueMicrotask(r));
      const erOut = (document.getElementById("g-er-out")?.textContent || "").trim();

      document.getElementById("g-act-inc").click();
      const actInp = document.getElementById("g-act-input");
      actInp.value = "kept";
      document.getElementById("g-act-toggle").click();
      await new Promise(r => setTimeout(r, 15));
      const actHidden = getComputedStyle(document.getElementById("g-act-panel")).display;
      document.getElementById("g-act-toggle").click();
      await new Promise(r => setTimeout(r, 15));
      const actShown = getComputedStyle(document.getElementById("g-act-panel")).display;
      const actKept = (document.getElementById("g-act-count")?.textContent || "").trim() + ":" + actInp.value;

      document.getElementById("g-sync-btn").click();
      await new Promise(r => queueMicrotask(r));
      const syncOut = (document.getElementById("g-sync-probe")?.textContent || "").trim();

      const faInp = document.getElementById("g-fa-input");
      faInp.value = "x1";
      document.getElementById("g-fa-override").click();
      await new Promise(r => setTimeout(r, 20));
      const faOut = (document.getElementById("g-fa-res")?.textContent || "").trim() + ":" + faInp.value;

      const rfrInp = document.getElementById("g-rfr-input");
      rfrInp.value = "ed";
      document.getElementById("g-rfr-btn").click();
      await new Promise(r => setTimeout(r, 40));
      const rfrOut = rfrInp.value;

      const metaBefore = document.head.querySelectorAll('meta[name="g-hoisted-meta"]').length;
      document.getElementById("g-preload-btn").click();
      await new Promise(r => queueMicrotask(r));
      const metaAfter = document.head.querySelectorAll('meta[name="g-hoisted-meta"]').length;
      const preCnt = document.head.querySelectorAll('link[rel="preload"][href*="a.woff2"]').length;

      document.getElementById("g-ce")?.dispatchEvent(new CustomEvent("Ping", { detail: "ok" }));
      await new Promise(r => setTimeout(r, 15));
      const ceOut = (document.getElementById("g-ce")?.textContent || "").trim() + ":" + (document.getElementById("g-ce-ev")?.textContent || "").trim();
      const pureOut = (document.getElementById("g-pure-out")?.textContent || "").trim();

      const wallMs = +(performance.now() - t0).toFixed(2);
      return { wallMs, check: [chOut, erOut, actHidden, actShown, actKept, syncOut, faOut, rfrOut, metaBefore, metaAfter, preCnt, ceOut, pureOut].join("|") };
    })()`));

    // Phase 6: Full Unmount & Cleanup Symmetry Verification
    phases.push(await evalPhase("6. Full Unmount & Cleanup Audit", `(async () => {
      const t0 = performance.now();
      document.getElementById("g-toggle-mount").click();
      await new Promise(r => setTimeout(r, 100));
      const wallMs = +(performance.now() - t0).toFixed(2);
      const m = window.__gauntlet || {};
      const stylesLeft = document.querySelectorAll("style[data-gauntlet-accent]").length;
      const check = [
        "stylesLeft=" + stylesLeft,
        "ins=" + (m.insertionMounts === m.insertionCleanups && m.insertionMounts > 0 ? "sym" : m.insertionMounts + "/" + m.insertionCleanups),
        "lay=" + (m.layoutMounts === m.layoutCleanups && m.layoutMounts > 0 ? "sym" : m.layoutMounts + "/" + m.layoutCleanups),
        "eff=" + (m.effectMounts === m.effectCleanups && m.effectMounts > 0 ? "sym" : m.effectMounts + "/" + m.effectCleanups),
        "ref=" + (m.refMounts === m.refCleanups && m.refMounts > 0 ? "sym" : m.refMounts + "/" + m.refCleanups),
        "store=" + (m.storeSubs === m.storeUnsubs && m.storeSubs > 0 ? "sym" : m.storeSubs + "/" + m.storeUnsubs),
      ].join("|");
      return { wallMs, check };
    })()`));

    const peakHeapMB = Math.max(...phases.map((x) => x.heapMB));
    const memPostUnmount = await gcMetrics();

    return {
      phases,
      totalScriptMs: +phases.reduce((a, b) => a + b.scriptMs, 0).toFixed(2),
      totalLayoutMs: +phases.reduce((a, b) => a + b.layoutMs, 0).toFixed(2),
      memory: {
        baselineMB: memBaseline.heapMB,
        mountedMB: memMounted.heapMB,
        mountDeltaMB: +(memMounted.heapMB - memBaseline.heapMB).toFixed(2),
        peakMB: peakHeapMB,
        postUnmountMB: memPostUnmount.heapMB,
        leakDeltaMB: +(memPostUnmount.heapMB - memBaseline.heapMB).toFixed(2),
        mountedNodes: memMounted.nodes,
        postUnmountNodes: memPostUnmount.nodes,
      },
    };
  } finally {
    cdp.close();
    try { await fetch(`http://127.0.0.1:${debugPort}/json/close/${tab.id}`); } catch {}
  }
}

async function runMedian(debugPort, url, label) {
  console.log(`  Warming up ${label}...`);
  await runSinglePass(debugPort, url);
  const runs = [];
  for (let i = 0; i < RUNS; i++) {
    console.log(`  Measuring ${label} (run ${i + 1}/${RUNS})...`);
    runs.push(await runSinglePass(debugPort, url));
  }
  const phaseCount = runs[0].phases.length;
  const phases = [];
  for (let p = 0; p < phaseCount; p++) {
    phases.push({
      name: runs[0].phases[p].name,
      scriptMs: median(runs.map((r) => r.phases[p].scriptMs)),
      layoutMs: median(runs.map((r) => r.phases[p].layoutMs)),
      wallMs: median(runs.map((r) => r.phases[p].wallMs)),
      heapMB: median(runs.map((r) => r.phases[p].heapMB)),
      check: runs[runs.length - 1].phases[p].check,
    });
  }
  return {
    phases,
    totalScriptMs: median(runs.map((r) => r.totalScriptMs)),
    totalLayoutMs: median(runs.map((r) => r.totalLayoutMs)),
    memory: {
      baselineMB: median(runs.map((r) => r.memory.baselineMB)),
      mountedMB: median(runs.map((r) => r.memory.mountedMB)),
      mountDeltaMB: median(runs.map((r) => r.memory.mountDeltaMB)),
      peakMB: median(runs.map((r) => r.memory.peakMB)),
      postUnmountMB: median(runs.map((r) => r.memory.postUnmountMB)),
      leakDeltaMB: median(runs.map((r) => r.memory.leakDeltaMB)),
      mountedNodes: median(runs.map((r) => r.memory.mountedNodes)),
      postUnmountNodes: median(runs.map((r) => r.memory.postUnmountNodes)),
    },
  };
}

async function main() {
  if (!existsSync(NAT_BIN)) {
    throw new Error(`nat binary not found at ${NAT_BIN}. Run "go build -o nat ./cmd/nat" first or set NAT_BIN.`);
  }

  if (!SKIP_BUILD) {
    console.log("1/3 Building Classic React 19 (Vite)...");
    execSync(process.platform === "win32" ? "npm.cmd run build" : "npm run build", { cwd: BENCH_DIR, stdio: "inherit" });
    console.log("2/3 Building React 19 + React Compiler (babel-plugin-react-compiler)...");
    execSync(process.platform === "win32" ? "npm.cmd run build:compiled" : "npm run build:compiled", { cwd: BENCH_DIR, stdio: "inherit" });
    console.log("3/3 Compiling with Native Next (nat)...");
    execSync(`"${NAT_BIN}" compile "${BENCH_DIR}"`, { cwd: ROOT, stdio: "inherit" });
  }

  const bundles = {
    classicReact: measureJS(path.join(BENCH_DIR, "dist", "assets")),
    reactCompiler: measureJS(path.join(BENCH_DIR, "dist-compiled", "assets")),
    nat: measureJS(path.join(BENCH_DIR, ".vercel", "output", "static", "_nn")),
  };

  const srvClassic = await startStaticServer(path.join(BENCH_DIR, "dist"), 4611);
  const srvCompiled = await startStaticServer(path.join(BENCH_DIR, "dist-compiled"), 4613);
  const nccProc = spawn(NAT_BIN, ["start", BENCH_DIR, "-p", "4612"], { cwd: ROOT, stdio: "ignore" });
  const tmpDir = mkdtempSync(path.join(os.tmpdir(), "nat-gauntlet-"));
  const chrome = spawn(findChrome(), [
    "--headless=new", "--remote-debugging-port=9297", `--user-data-dir=${tmpDir}`, "--disable-gpu", "--no-sandbox", "about:blank",
  ], { stdio: "ignore" });

  try {
    await sleep(2200);
    console.log(`\nRunning Headless Chrome CDP Gauntlet (1 warmup + ${RUNS}-run median)...`);
    const classic = await runMedian(9297, "http://127.0.0.1:4611/", "Classic React 19");
    const compiler = await runMedian(9297, "http://127.0.0.1:4613/", "React 19 + React Compiler");
    const nat = await runMedian(9297, "http://127.0.0.1:4612/", "Native Next (nat)");

    console.log("\n=== REACT 19 ALL-20-PRIMITIVES GAUNTLET (Median of " + RUNS + " runs) ===");
    console.log("Phase".padEnd(40), "| Classic  | R-Comp   | nat AOT  | vs Classic | vs R-Comp | Parity");
    console.log("-".repeat(108));
    let parityPass = 0;
    for (let i = 0; i < classic.phases.length; i++) {
      const a = classic.phases[i], b = compiler.phases[i], c = nat.phases[i];
      const vsA = c.scriptMs > 0 ? (a.scriptMs / c.scriptMs).toFixed(2) + "x" : "inf";
      const vsB = c.scriptMs > 0 ? (b.scriptMs / c.scriptMs).toFixed(2) + "x" : "inf";
      const ok = a.check === c.check && b.check === c.check;
      if (ok) parityPass++;
      console.log(
        a.name.padEnd(40),
        `| ${(a.scriptMs + "ms").padStart(8)} | ${(b.scriptMs + "ms").padStart(8)} | ${(c.scriptMs + "ms").padStart(8)} | ${vsA.padStart(10)} | ${vsB.padStart(9)} | ${ok ? "PASS" : "DIFF"}`
      );
      if (!ok) {
        console.log(`    Classic : ${a.check}`);
        console.log(`    R-Comp  : ${b.check}`);
        console.log(`    nat AOT : ${c.check}`);
      }
    }
    console.log("-".repeat(108));
    const totVsA = (classic.totalScriptMs / nat.totalScriptMs).toFixed(2) + "x";
    const totVsB = (compiler.totalScriptMs / nat.totalScriptMs).toFixed(2) + "x";
    console.log(
      "TOTAL V8 SCRIPT DURATION".padEnd(40),
      `| ${(classic.totalScriptMs + "ms").padStart(8)} | ${(compiler.totalScriptMs + "ms").padStart(8)} | ${(nat.totalScriptMs + "ms").padStart(8)} | ${totVsA.padStart(10)} | ${totVsB.padStart(9)} | ${parityPass}/${classic.phases.length}`
    );

    console.log("\n=== FORCED-GC MEMORY PROFILE ===");
    console.log("Metric".padEnd(32), "| Classic  | R-Comp   | nat AOT  | nat vs R-Comp");
    console.log("-".repeat(82));
    const memRows = [
      ["Baseline Heap (pre-mount, GC)", classic.memory.baselineMB, compiler.memory.baselineMB, nat.memory.baselineMB],
      ["Mounted Retained Heap (GC)", classic.memory.mountedMB, compiler.memory.mountedMB, nat.memory.mountedMB],
      ["Peak Working Heap (stress)", classic.memory.peakMB, compiler.memory.peakMB, nat.memory.peakMB],
      ["Post-Unmount Retained Heap (GC)", classic.memory.postUnmountMB, compiler.memory.postUnmountMB, nat.memory.postUnmountMB],
      ["Post-Unmount Leak Delta", classic.memory.leakDeltaMB, compiler.memory.leakDeltaMB, nat.memory.leakDeltaMB],
    ];
    for (const [label, a, b, c] of memRows) {
      const ratio = c > 0 ? (b / c).toFixed(2) + "x lower" : "—";
      console.log(label.padEnd(32), `| ${(a + " MB").padStart(8)} | ${(b + " MB").padStart(8)} | ${(c + " MB").padStart(8)} | ${ratio}`);
    }

    console.log("\n=== CLIENT JS BUNDLE SIZE ===");
    console.log("Classic React 19 :", bundles.classicReact);
    console.log("React Compiler   :", bundles.reactCompiler);
    console.log("Native Next (nat):", bundles.nat);

    const payload = {
      generatedAt: new Date().toISOString(),
      runs: RUNS,
      parity: `${parityPass}/${classic.phases.length}`,
      bundles,
      classic,
      compiler,
      nat,
    };
    writeFileSync(path.join(BENCH_DIR, "results.json"), JSON.stringify(payload, null, 2));
    console.log("\nSaved results to benchmarks/react19-gauntlet/results.json");
  } finally {
    killTree(chrome);
    killTree(nccProc);
    srvClassic.close();
    srvCompiled.close();
    await sleep(400);
    try { rmSync(tmpDir, { recursive: true, force: true }); } catch {}
  }
}

main().catch((e) => { console.error(e); process.exit(1); });
