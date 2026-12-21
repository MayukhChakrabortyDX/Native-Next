#!/usr/bin/env node
/**
 * Native Next (ncc) — Standardised Client-Side Performance Benchmark (CDP)
 *
 * Uses local Chrome/Edge headless via Chrome DevTools Protocol (zero npm deps;
 * uses Node 22 native WebSocket & fetch) to measure real browser runtime metrics
 * comparing `next start` vs. `ncc start`:
 *   - TTFB, FCP, LCP, DOMContentLoaded, Load
 *   - V8 Script Execution Time (CDP Performance.getMetrics ScriptDuration)
 *   - Layout + Style Recalc Duration
 *   - JS Heap Used (MB) & DOM Node Count
 *   - Actual Route JS Transferred & Decoded (bytes loaded on that route only)
 *   - Console Error Count
 *
 * Usage:
 *   node scripts/perf-benchmark.mjs
 *   node scripts/perf-benchmark.mjs --runs=5 --only=website
 */

import { spawn } from "node:child_process";
import { existsSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import os from "node:os";

const ROOT = resolve(import.meta.dirname, "..");
const NCC_BIN = join(ROOT, process.platform === "win32" ? "ncc.exe" : "ncc");
const NPX_CMD = process.platform === "win32" ? "npx.cmd" : "npx";

const args = process.argv.slice(2);
const RUNS = Number(args.find((a) => a.startsWith("--runs="))?.slice(7) || 5);
const ONLY = args.find((a) => a.startsWith("--only="))?.slice(7) || "";

const TARGETS = [
  {
    name: "website",
    label: "Native Next Marketing Site (`/`)",
    dir: join(ROOT, "website"),
    path: "/",
  },
  {
    name: "website-docs",
    label: "Native Next Marketing Site (`/docs`)",
    dir: join(ROOT, "website"),
    path: "/docs",
  },
  {
    name: "arhamkhnz",
    label: "arhamkhnz/next-shadcn-admin-dashboard (`/dashboard/default`)",
    dir: join(ROOT, "tests", "next-shadcn-admin-dashboard"),
    path: "/dashboard/default",
  },
  {
    name: "tailadmin",
    label: "TailAdmin/free-nextjs-admin-dashboard (`/en`)",
    dir: join(ROOT, "tests", "free-nextjs-admin-dashboard"),
    path: "/en",
  },
  {
    name: "kiranism",
    label: "Kiranism/next-shadcn-dashboard-starter (`/dashboard/overview`)",
    dir: join(ROOT, "tests", "next-shadcn-dashboard-starter"),
    path: "/dashboard/overview",
  },
  {
    name: "next16-commerce",
    label: "aurorascharff/next16-commerce (`/`)",
    dir: join(ROOT, "tests", "next16-commerce"),
    path: "/",
  },
];

function findChrome() {
  const candidates =
    process.platform === "win32"
      ? [
          process.env.CHROME_PATH,
          "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe",
          "C:\\Program Files (x86)\\Google\\Chrome\\Application\\chrome.exe",
          join(process.env.LOCALAPPDATA || "", "Google\\Chrome\\Application\\chrome.exe"),
          "C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe",
          "C:\\Program Files\\Microsoft\\Edge\\Application\\msedge.exe",
        ]
      : [
          process.env.CHROME_PATH,
          "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/usr/bin/google-chrome",
          "/usr/bin/chromium",
          "/usr/bin/chromium-browser",
        ];
  for (const p of candidates) {
    if (p && existsSync(p)) return p;
  }
  throw new Error("Chrome/Edge binary not found. Set CHROME_PATH env var.");
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function waitForHttp(url, timeoutMs = 15_000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      const ac = new AbortController();
      const t = setTimeout(() => ac.abort(), 3000);
      const res = await fetch(url, { signal: ac.signal });
      clearTimeout(t);
      if (res.status < 600) return;
    } catch {}
    await sleep(150);
  }
  throw new Error(`Timed out waiting for ${url}`);
}

function startServer(cmd, cmdArgs, cwd) {
  const child = spawn(cmd, cmdArgs, {
    cwd,
    shell: process.platform === "win32" && /\.(cmd|bat)$/i.test(cmd),
    stdio: ["ignore", "pipe", "pipe"],
    env: { ...process.env, NEXT_TELEMETRY_DISABLED: "1" },
  });
  return child;
}

function killTree(child) {
  if (!child || child.killed) return;
  if (process.platform === "win32") {
    spawn("taskkill", ["/pid", String(child.pid), "/T", "/F"], { stdio: "ignore" });
  } else {
    try {
      child.kill("SIGKILL");
    } catch {}
  }
}

class CDPClient {
  constructor(wsUrl) {
    this.wsUrl = wsUrl;
    this.id = 0;
    this.pending = new Map();
    this.listeners = new Map();
  }
  async connect() {
    this.ws = new WebSocket(this.wsUrl);
    await new Promise((resolve, reject) => {
      this.ws.addEventListener("open", resolve, { once: true });
      this.ws.addEventListener("error", reject, { once: true });
    });
    this.ws.addEventListener("message", (ev) => {
      const msg = JSON.parse(String(ev.data));
      if (msg.id && this.pending.has(msg.id)) {
        const { resolve, reject } = this.pending.get(msg.id);
        this.pending.delete(msg.id);
        if (msg.error) reject(new Error(msg.error.message));
        else resolve(msg.result);
      } else if (msg.method) {
        const list = this.listeners.get(msg.method);
        if (list) for (const fn of list) fn(msg.params);
      }
    });
  }
  send(method, params = {}, timeoutMs = 12_000) {
    const id = ++this.id;
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        if (this.pending.has(id)) {
          this.pending.delete(id);
          reject(new Error(`CDP timeout on ${method} after ${timeoutMs}ms`));
        }
      }, timeoutMs);
      this.pending.set(id, {
        resolve: (v) => { clearTimeout(timer); resolve(v); },
        reject: (e) => { clearTimeout(timer); reject(e); },
      });
      this.ws.send(JSON.stringify({ id, method, params }));
    });
  }
  on(method, fn) {
    if (!this.listeners.has(method)) this.listeners.set(method, []);
    this.listeners.get(method).push(fn);
  }
  close() {
    try {
      this.ws?.close();
    } catch {}
  }
}

async function measureOnce(debugPort, url) {
  // Open a fresh tab for clean Performance.getMetrics counters
  const tabRes = await fetch(`http://127.0.0.1:${debugPort}/json/new?about:blank`, { method: "PUT" });
  const tab = await tabRes.json();
  const cdp = new CDPClient(tab.webSocketDebuggerUrl);
  await cdp.connect();

  try {
    await cdp.send("Page.enable");
    await cdp.send("Network.enable");
    await cdp.send("Runtime.enable");
    await cdp.send("Performance.enable");
    await cdp.send("Emulation.setDeviceMetricsOverride", {
      width: 1280,
      height: 800,
      deviceScaleFactor: 1,
      mobile: false,
    });
    await cdp.send("Network.setCacheDisabled", { cacheDisabled: true });

    // Inject PerformanceObserver before any page script runs to capture LCP & Long Tasks
    await cdp.send("Page.addScriptToEvaluateOnNewDocument", {
      source: `
        window.__perfData = { lcp: 0, longTaskMs: 0, longTaskCount: 0 };
        try {
          new PerformanceObserver((list) => {
            const entries = list.getEntries();
            if (entries.length) window.__perfData.lcp = entries[entries.length - 1].startTime;
          }).observe({ type: "largest-contentful-paint", buffered: true });
        } catch {}
        try {
          new PerformanceObserver((list) => {
            for (const e of list.getEntries()) {
              window.__perfData.longTaskCount++;
              window.__perfData.longTaskMs += Math.max(0, e.duration - 50);
            }
          }).observe({ type: "longtask", buffered: true });
        } catch {}
      `,
    });

    const origin = new URL(url).origin;
    const reqMeta = new Map();
    let jsRequests = 0;
    let jsTransferBytes = 0;
    let jsDecodedBytes = 0;
    let cssTransferBytes = 0;
    let consoleErrors = 0;

    cdp.on("Network.responseReceived", (p) => {
      const u = p.response?.url || "";
      if (!u.startsWith(origin)) return;
      const mime = (p.response?.mimeType || "").toLowerCase();
      const isJS = mime.includes("javascript") || /\.m?js(\?|$)/i.test(u);
      const isCSS = mime.includes("css") || /\.css(\?|$)/i.test(u);
      reqMeta.set(p.requestId, { isJS, isCSS, url: u });
      if (isJS) jsRequests++;
    });

    cdp.on("Network.loadingFinished", (p) => {
      const meta = reqMeta.get(p.requestId);
      if (!meta) return;
      if (meta.isJS) jsTransferBytes += p.encodedDataLength || 0;
      if (meta.isCSS) cssTransferBytes += p.encodedDataLength || 0;
    });

    cdp.on("Runtime.exceptionThrown", () => {
      consoleErrors++;
    });
    cdp.on("Runtime.consoleAPICalled", (p) => {
      if (p.type === "error") consoleErrors++;
    });

    const loadDone = new Promise((resolve) => {
      cdp.on("Page.loadEventFired", resolve);
    });

    await cdp.send("Page.navigate", { url });
    await Promise.race([loadDone, sleep(15_000)]);
    // Allow hydration / async islands / LCP to settle
    await sleep(1200);

    // Query decodedBodySize of local JS scripts + Navigation/Paint timings
    const evalRes = await cdp.send("Runtime.evaluate", {
      returnByValue: true,
      expression: `(() => {
        const nav = performance.getEntriesByType("navigation")[0];
        const paints = performance.getEntriesByType("paint");
        const fcp = paints.find((p) => p.name === "first-contentful-paint")?.startTime || 0;
        let jsDecoded = 0;
        let jsTransfer = 0;
        for (const r of performance.getEntriesByType("resource")) {
          if (r.name.startsWith(location.origin) && (r.initiatorType === "script" || /\\.m?js(\\?|$)/i.test(r.name))) {
            jsDecoded += r.decodedBodySize || 0;
            jsTransfer += r.transferSize || 0;
          }
        }
        return {
          ttfb: nav ? nav.responseStart - nav.requestStart : 0,
          dcl: nav ? nav.domContentLoadedEventEnd - nav.startTime : 0,
          load: nav ? nav.loadEventEnd - nav.startTime : 0,
          fcp,
          lcp: window.__perfData?.lcp || fcp,
          tbt: window.__perfData?.longTaskMs || 0,
          jsDecoded,
          jsTransfer,
          textLen: (document.body?.innerText || "").trim().length,
        };
      })()`,
    });
    const navData = evalRes.result?.value || {};
    jsDecodedBytes = navData.jsDecoded || 0;
    if (navData.jsTransfer > jsTransferBytes) jsTransferBytes = navData.jsTransfer;

    const perfRes = await cdp.send("Performance.getMetrics");
    const mMap = Object.fromEntries((perfRes.metrics || []).map((m) => [m.name, m.value]));

    return {
      ttfbMs: navData.ttfb || 0,
      fcpMs: navData.fcp || 0,
      lcpMs: navData.lcp || 0,
      dclMs: navData.dcl || 0,
      loadMs: navData.load || 0,
      tbtMs: navData.tbt || 0,
      scriptMs: (mMap.ScriptDuration || 0) * 1000,
      layoutStyleMs: ((mMap.LayoutDuration || 0) + (mMap.RecalcStyleDuration || 0)) * 1000,
      heapMB: (mMap.JSHeapUsedSize || 0) / (1024 * 1024),
      domNodes: mMap.Nodes || 0,
      jsRequests,
      jsTransferKB: jsTransferBytes / 1024,
      jsDecodedKB: jsDecodedBytes / 1024,
      cssTransferKB: cssTransferBytes / 1024,
      consoleErrors,
      textLen: navData.textLen || 0,
    };
  } finally {
    cdp.close();
    try {
      await fetch(`http://127.0.0.1:${debugPort}/json/close/${tab.id}`);
    } catch {}
  }
}

function median(arr) {
  const s = [...arr].sort((a, b) => a - b);
  const mid = Math.floor(s.length / 2);
  return s.length % 2 ? s[mid] : (s[mid - 1] + s[mid]) / 2;
}

function aggregate(samples) {
  const keys = Object.keys(samples[0]);
  const out = {};
  for (const k of keys) {
    out[k] = Number(median(samples.map((s) => s[k])).toFixed(2));
  }
  return out;
}

async function benchmarkUrl(debugPort, label, url) {
  // 1 warmup run (discarded)
  await measureOnce(debugPort, url);
  const samples = [];
  for (let i = 0; i < RUNS; i++) {
    samples.push(await measureOnce(debugPort, url));
  }
  const med = aggregate(samples);
  console.log(
    `  ${label.padEnd(8)} | TTFB=${med.ttfbMs}ms | FCP=${med.fcpMs}ms | LCP=${med.lcpMs}ms | Script=${med.scriptMs}ms | Heap=${med.heapMB}MB | JS=${med.jsDecodedKB}KB (${med.jsRequests} reqs) | DOM=${med.domNodes} | errs=${med.consoleErrors}`
  );
  return { median: med, samples };
}

async function main() {
  const chromePath = findChrome();
  const userDataDir = mkdtempSync(join(os.tmpdir(), "ncc-perf-chrome-"));
  const debugPort = 9229;

  console.log(`Launching headless Chrome: ${chromePath}`);
  const chrome = spawn(
    chromePath,
    [
      "--headless=new",
      `--remote-debugging-port=${debugPort}`,
      `--user-data-dir=${userDataDir}`,
      "--disable-gpu",
      "--no-first-run",
      "--no-default-browser-check",
      "--disable-background-networking",
      "--disable-extensions",
      "about:blank",
    ],
    { stdio: "ignore" }
  );

  const results = [];
  try {
    await waitForHttp(`http://127.0.0.1:${debugPort}/json/version`, 15_000);
    const selected = ONLY ? TARGETS.filter((t) => t.name === ONLY) : TARGETS;

    // Group by directory so we only start each server pair once per project
    const byDir = new Map();
    for (const t of selected) {
      if (!byDir.has(t.dir)) byDir.set(t.dir, []);
      byDir.get(t.dir).push(t);
    }

    for (const [dir, items] of byDir) {
      const hasNext = existsSync(join(dir, ".next", "BUILD_ID"));
      const hasNcc = existsSync(join(dir, "fast_build"));
      if (!hasNext && !hasNcc) {
        console.log(`[skip] ${dir} missing .next and fast_build (run scripts/benchmark.mjs first)`);
        continue;
      }

      const nextPort = 4101;
      const nccPort = 4102;
      const nextSrv = hasNext ? startServer(NPX_CMD, ["next", "start", "-p", String(nextPort)], dir) : null;
      const nccSrv = hasNcc ? startServer(NCC_BIN, ["start", join(dir, "fast_build"), "--port", String(nccPort)], ROOT) : null;

      try {
        if (nextSrv) {
          try { await waitForHttp(`http://127.0.0.1:${nextPort}${items[0].path}`, 25_000); } catch {}
        }
        if (nccSrv) {
          try { await waitForHttp(`http://127.0.0.1:${nccPort}${items[0].path}`, 25_000); } catch {}
        }

        for (const t of items) {
          console.log(`\n=== Client Perf: ${t.label} (${RUNS} runs + 1 warmup, cache disabled) ===`);
          let nextRes = null;
          let nccRes = null;
          if (nextSrv) {
            try { nextRes = await benchmarkUrl(debugPort, "Next.js", `http://127.0.0.1:${nextPort}${t.path}`); }
            catch (e) { console.log(`  Next.js  | ERROR: ${e.message}`); }
          } else {
            console.log(`  Next.js  | SKIP (no .next/BUILD_ID)`);
          }
          if (nccSrv) {
            try { nccRes = await benchmarkUrl(debugPort, "ncc", `http://127.0.0.1:${nccPort}${t.path}`); }
            catch (e) { console.log(`  ncc      | ERROR: ${e.message}`); }
          }
          results.push({
            name: t.name,
            label: t.label,
            path: t.path,
            next: nextRes ? nextRes.median : null,
            ncc: nccRes ? nccRes.median : null,
          });
        }
      } finally {
        killTree(nextSrv);
        killTree(nccSrv);
        await sleep(500);
      }
    }
  } finally {
    killTree(chrome);
    await sleep(400);
    try {
      rmSync(userDataDir, { recursive: true, force: true });
    } catch {}
  }

  const report = {
    generatedAt: new Date().toISOString(),
    runsPerTarget: RUNS,
    machine: {
      cpu: os.cpus()[0]?.model || "unknown",
      cores: os.cpus().length,
      platform: `${os.platform()} ${os.arch()}`,
      node: process.version,
    },
    results,
  };

  writeFileSync(join(ROOT, "perf-benchmarks.json"), JSON.stringify(report, null, 2) + "\n");

  const lines = [
    "# Native Next (`ncc`) — Client-Side Runtime Performance Benchmarks",
    "",
    `Real headless Chrome (CDP) measurements comparing \`next start\` vs. \`ncc start\` (**median of ${RUNS} cold-cache navigations** + 1 discarded warmup per route, \`1280×800\`).`,
    "",
    "## Environment & Reproduction",
    "",
    `- **Generated:** \`${report.generatedAt}\``,
    `- **Machine:** ${report.machine.cpu} (${report.machine.cores} cores) · \`${report.machine.platform}\``,
    `- **Runtime:** Node \`${report.machine.node}\``,
    "",
    "```bash",
    "node scripts/perf-benchmark.mjs",
    "```",
    "",
    "## Results (Median of " + RUNS + " Runs)",
    "",
    "| Route | Metric | Next.js (`next start`) | Native Next (`ncc start`) | Delta |",
    "|---|---|---:|---:|---:|",
  ];

  const pct = (a, b) => {
    if (!a) return "—";
    const d = ((b - a) / a) * 100;
    return (d > 0 ? "+" : "") + d.toFixed(1) + "%";
  };

  const fmtVal = (v, unit) => (v == null ? "—" : `${v.toFixed(1)} ${unit}`);
  for (const r of results) {
    const n = r.next;
    const c = r.ncc;
    lines.push(`| **${r.label}** | **Route JS Decoded** | ${n ? `${n.jsDecodedKB.toFixed(1)} KB (${n.jsRequests} reqs)` : "—"} | ${c ? `**${c.jsDecodedKB.toFixed(1)} KB** (${c.jsRequests} reqs)` : "—"} | **${n && c ? pct(n.jsDecodedKB, c.jsDecodedKB) : "—"}** |`);
    lines.push(`| | **V8 Script Exec Time** | ${n ? fmtVal(n.scriptMs, "ms") : "—"} | ${c ? `**${fmtVal(c.scriptMs, "ms")}**` : "—"} | **${n && c ? pct(n.scriptMs, c.scriptMs) : "—"}** |`);
    lines.push(`| | **JS Heap Used** | ${n ? `${n.heapMB.toFixed(2)} MB` : "—"} | ${c ? `**${c.heapMB.toFixed(2)} MB**` : "—"} | **${n && c ? pct(n.heapMB, c.heapMB) : "—"}** |`);
    lines.push(`| | **TTFB** | ${n ? fmtVal(n.ttfbMs, "ms") : "—"} | ${c ? `**${fmtVal(c.ttfbMs, "ms")}**` : "—"} | ${n && c ? pct(n.ttfbMs, c.ttfbMs) : "—"} |`);
    lines.push(`| | **FCP** | ${n ? fmtVal(n.fcpMs, "ms") : "—"} | ${c ? `**${fmtVal(c.fcpMs, "ms")}**` : "—"} | ${n && c ? pct(n.fcpMs, c.fcpMs) : "—"} |`);
    lines.push(`| | **LCP** | ${n ? fmtVal(n.lcpMs, "ms") : "—"} | ${c ? `**${fmtVal(c.lcpMs, "ms")}**` : "—"} | ${n && c ? pct(n.lcpMs, c.lcpMs) : "—"} |`);
    lines.push(`| | **DOMContentLoaded / Load** | ${n ? `${n.dclMs.toFixed(1)} ms / ${n.loadMs.toFixed(1)} ms` : "—"} | ${c ? `**${c.dclMs.toFixed(1)} ms / ${c.loadMs.toFixed(1)} ms**` : "—"} | ${n && c ? pct(n.loadMs, c.loadMs) : "—"} |`);
    lines.push(`| | **Layout + Style Time** | ${n ? fmtVal(n.layoutStyleMs, "ms") : "—"} | ${c ? `**${fmtVal(c.layoutStyleMs, "ms")}**` : "—"} | ${n && c ? pct(n.layoutStyleMs, c.layoutStyleMs) : "—"} |`);
    lines.push(`| | **DOM Nodes / Console Errs** | ${n ? `${n.domNodes} / ${n.consoleErrors}` : "—"} | ${c ? `${c.domNodes} / ${c.consoleErrors}` : "—"} | — |`);
  }

  writeFileSync(join(ROOT, "PERF_BENCHMARKS.md"), lines.join("\n") + "\n");
  console.log(`\nWrote ${join(ROOT, "PERF_BENCHMARKS.md")} and ${join(ROOT, "perf-benchmarks.json")}`);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
