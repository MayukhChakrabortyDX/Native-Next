import http from "node:http";
import fs from "node:fs";
import path from "node:path";
import zlib from "node:zlib";
import { execSync, spawn } from "node:child_process";
import { fileURLToPath } from "node:url";

const DIR = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(DIR, "..", "..");
const CHROME = "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe";

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const median = (arr) => {
  const s = [...arr].sort((a, b) => a - b);
  return s[Math.floor(s.length / 2)];
};

function measureBundle(staticDir) {
  let raw = 0, gz = 0, files = 0;
  const walk = (d) => {
    if (!fs.existsSync(d)) return;
    for (const ent of fs.readdirSync(d, { withFileTypes: true })) {
      const full = path.join(d, ent.name);
      if (ent.isDirectory()) walk(full);
      else if (ent.name.endsWith(".js")) {
        const buf = fs.readFileSync(full);
        raw += buf.length;
        gz += zlib.gzipSync(buf, { level: 9 }).length;
        files++;
      }
    }
  };
  walk(staticDir);
  return { files, rawKB: +(raw / 1024).toFixed(2), gzipKB: +(gz / 1024).toFixed(2) };
}

function serveDir(dir) {
  const mime = { ".html": "text/html", ".js": "application/javascript", ".css": "text/css" };
  return new Promise((resolve) => {
    const srv = http.createServer((req, res) => {
      const p = (req.url || "/").split("?")[0];
      const f = path.join(dir, p === "/" ? "index.html" : p);
      if (fs.existsSync(f) && fs.statSync(f).isFile()) {
        res.writeHead(200, {
          "Content-Type": mime[path.extname(f)] || "application/octet-stream",
          "Cross-Origin-Opener-Policy": "same-origin",
          "Cross-Origin-Embedder-Policy": "require-corp",
        });
        fs.createReadStream(f).pipe(res);
      } else {
        res.writeHead(404);
        res.end("not found");
      }
    });
    srv.listen(0, "127.0.0.1", () => resolve({ srv, port: srv.address().port }));
  });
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
  const dom = await cdp.send("Memory.getDOMCounters");
  const m = Object.fromEntries(metrics.map((x) => [x.name, x.value]));
  return {
    scriptMs: +(m.ScriptDuration * 1000).toFixed(2),
    layoutMs: +((m.LayoutDuration + m.RecalcStyleDuration) * 1000).toFixed(2),
    heapMB: +(m.JSHeapUsedSize / (1024 * 1024)).toFixed(2),
    blinkNodes: dom.nodes,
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
    await sleep(750);

    const gcMetrics = async () => {
      await cdp.send("HeapProfiler.collectGarbage");
      await cdp.send("HeapProfiler.collectGarbage");
      await sleep(25);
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
      const val = r.result?.value || { check: "ERR" };
      return {
        name,
        scriptMs: +(m1.scriptMs - m0.scriptMs).toFixed(2),
        layoutMs: +(m1.layoutMs - m0.layoutMs).toFixed(2),
        heapMB: m1.heapMB,
        check: String(val.check || "").trim(),
      };
    };

    const phases = [];

    // Phase 0: Cold Mount (~210 mixed components: 30 mixed KPI cards + 150 table rows + form + search)
    phases.push(await evalPhase("0. Cold Mount (Mixed App)", `(async () => {
      document.getElementById("rw-toggle-mount").click();
      await new Promise(r => setTimeout(r, 120));
      const rows = document.querySelectorAll("[data-rw-row]").length;
      const cards = document.querySelectorAll("[data-kpi]").length;
      const badges = document.querySelectorAll("[data-badge-btn]").length;
      const tbl = (document.getElementById("rw-table-summary")?.textContent || "").trim();
      return { check: "rows=" + rows + "|cards=" + cards + "|badges=" + badges + "|" + tbl };
    })()`));
    const memMounted = await gcMetrics();

    // Phase 1: External Table Operations (150 keyed rows: 40 cell edits, 40 swap-2, 40 rotate, 30 sort/filter)
    // Chunked by 10 with setTimeout(0) so every framework flushes frames & never trips burst guards.
    phases.push(await evalPhase("1. Table (Edit/Swap/Rotate/Sort)", `(async () => {
      const edit = document.getElementById("rw-tbl-edit");
      const swap = document.getElementById("rw-tbl-swap");
      const rot = document.getElementById("rw-tbl-rotate");
      const sort = document.getElementById("rw-tbl-sort");
      const flt = document.getElementById("rw-tbl-filter");
      for (let i = 0; i < 40; i++) {
        edit.click();
        if (i % 10 === 9) await new Promise(r => setTimeout(r, 0));
        else await new Promise(r => queueMicrotask(r));
      }
      for (let i = 0; i < 40; i++) {
        swap.click();
        if (i % 10 === 9) await new Promise(r => setTimeout(r, 0));
        else await new Promise(r => queueMicrotask(r));
      }
      for (let i = 0; i < 40; i++) {
        rot.click();
        if (i % 10 === 9) await new Promise(r => setTimeout(r, 0));
        else await new Promise(r => queueMicrotask(r));
      }
      for (let i = 0; i < 30; i++) {
        if (i % 2 === 0) sort.click();
        else flt.click();
        if (i % 10 === 9) await new Promise(r => setTimeout(r, 0));
        else await new Promise(r => queueMicrotask(r));
      }
      await new Promise(r => setTimeout(r, 60));
      const tbl = (document.getElementById("rw-table-summary")?.textContent || "").trim();
      const firstRow = document.querySelector("#rw-tbody tr")?.getAttribute("data-rw-row") || "";
      const lastRow = document.querySelector("#rw-tbody tr:last-child")?.getAttribute("data-rw-row") || "";
      return { check: tbl + "|first=" + firstRow + "|last=" + lastRow };
    })()`));

    // Phase 2: External Form + Non-Trailing Early Returns (60 branch switches + 160 field updates)
    phases.push(await evalPhase("2. Form + Early Returns (220x)", `(async () => {
      for (let i = 0; i < 160; i++) {
        document.getElementById("rw-form-bump").click();
        if (i % 15 === 14) await new Promise(r => setTimeout(r, 0));
        else await new Promise(r => queueMicrotask(r));
      }
      for (let i = 0; i < 60; i++) {
        document.getElementById("rw-form-valid").click();
        if (i % 15 === 14) await new Promise(r => setTimeout(r, 0));
        else await new Promise(r => queueMicrotask(r));
      }
      await new Promise(r => setTimeout(r, 50));
      const title = (document.getElementById("rw-form-title")?.textContent || "").trim();
      const budget = (document.getElementById("rw-form-budget")?.textContent || "").trim();
      const rev = (document.getElementById("rw-form-rev")?.textContent || "").trim();
      const tier = (document.getElementById("rw-form-tier")?.textContent || "").trim();
      return { check: title + "|" + budget + "|rev=" + rev + "|" + tier };
    })()`));

    // Phase 3: Mixed HTML + Stateful Child Hole Slots (mutate badge state, 120 ticks + 30 toggles + 20 ctx flips)
    phases.push(await evalPhase("3. Mixed Cards + Stateful Holes", `(async () => {
      // Click first 3 badges to seed internal child state (must survive all parent updates & toggles!)
      const bBtns = document.querySelectorAll("[data-badge-btn]");
      bBtns[0].click(); bBtns[0].click();
      bBtns[1].click();
      bBtns[2].click(); bBtns[2].click(); bBtns[2].click();
      await new Promise(r => setTimeout(r, 15));

      const tickBtn = document.getElementById("rw-cards-tick");
      const alertBtn = document.getElementById("rw-cards-alert");
      const ctxBtn = document.getElementById("rw-ctx-flip");

      for (let i = 0; i < 120; i++) {
        tickBtn.click();
        if (i % 4 === 0) alertBtn.click();
        if (i % 6 === 0) ctxBtn.click();
        if (i % 15 === 14) await new Promise(r => setTimeout(r, 0));
        else await new Promise(r => queueMicrotask(r));
      }
      await new Promise(r => setTimeout(r, 50));
      const st = (document.getElementById("rw-cards-status")?.textContent || "").trim();
      const b0 = (document.querySelectorAll("[data-badge-btn]")[0]?.textContent || "").trim();
      const b1 = (document.querySelectorAll("[data-badge-btn]")[1]?.textContent || "").trim();
      const b2 = (document.querySelectorAll("[data-badge-btn]")[2]?.textContent || "").trim();
      const alerts = document.querySelectorAll("[data-alert-chip]").length;
      return { check: st + "|b=" + b0 + "," + b1 + "," + b2 + "|alerts=" + alerts };
    })()`));

    // Phase 4: Deferred Search Bursts + Interactivity (60 query steps + 10 pings)
    phases.push(await evalPhase("4. Deferred Search + Pings (70x)", `(async () => {
      const step = document.getElementById("rw-search-step");
      const ping = document.getElementById("rw-inp-ping");
      for (let i = 0; i < 60; i++) {
        step.click();
        if (i % 6 === 0) ping.click();
        if (i % 15 === 14) await new Promise(r => setTimeout(r, 0));
        else await new Promise(r => queueMicrotask(r));
      }
      await new Promise(r => setTimeout(r, 80));
      const out = (document.getElementById("rw-search-out")?.textContent || "").trim();
      const lis = document.querySelectorAll("#rw-search-list li").length;
      return { check: out + "|lis=" + lis };
    })()`));

    // Phase 5: Full Unmount & Cleanup Symmetry
    phases.push(await evalPhase("5. Full Unmount & Cleanup", `(async () => {
      document.getElementById("rw-toggle-mount").click();
      await new Promise(r => setTimeout(r, 100));
      const rw = window.__rw || {};
      const left = document.querySelectorAll("[data-rw-row],[data-kpi]").length;
      const bSym = rw.badgeMounts === rw.badgeCleanups ? "sym" : rw.badgeMounts + "/" + rw.badgeCleanups;
      const aSym = rw.alertMounts === rw.alertCleanups ? "sym" : rw.alertMounts + "/" + rw.alertCleanups;
      return { check: "left=" + left + "|badge=" + bSym + "|alert=" + aSym };
    })()`));

    const memPost = await gcMetrics();
    const peakMB = Math.max(...phases.map((p) => p.heapMB));
    const totalScriptMs = +phases.reduce((a, p) => a + p.scriptMs, 0).toFixed(2);
    const totalLayoutMs = +phases.reduce((a, p) => a + p.layoutMs, 0).toFixed(2);
    return { phases, totalScriptMs, totalLayoutMs, memBaseline, memMounted, memPost, peakMB };
  } finally {
    cdp.close();
    await fetch(`http://127.0.0.1:${debugPort}/json/close/${tab.id}`);
  }
}

console.log("1/4 Building Classic React 19 (Vite)...");
execSync("npm run build", { cwd: DIR, stdio: "inherit" });

console.log("2/4 Building React 19 + React Compiler...");
execSync("npm run build:compiled", { cwd: DIR, stdio: "inherit" });

console.log("3/4 Compiling with Old nat v0.4.0...");
execSync(`nat.cmd compile "${DIR}" -o "${path.join(DIR, ".out-old-nat")}"`, { cwd: REPO_ROOT, stdio: "inherit" });

console.log("4/4 Compiling with New nat (Tier 1 + Tier 2)...");
execSync(`"${path.join(REPO_ROOT, "nat.exe")}" compile "${DIR}" -o "${path.join(DIR, ".out-new-nat")}"`, { cwd: REPO_ROOT, stdio: "inherit" });

const targets = [
  { key: "classic", label: "Classic React 19", dir: path.join(DIR, "dist") },
  { key: "compiler", label: "React Compiler", dir: path.join(DIR, "dist-compiled") },
  { key: "oldNat", label: "Old nat v0.4.0", dir: path.join(DIR, ".out-old-nat", "static") },
  { key: "newNat", label: "New nat (T1+T2)", dir: path.join(DIR, ".out-new-nat", "static") },
];

const servers = {};
for (const t of targets) {
  servers[t.key] = await serveDir(t.dir);
}

const debugPort = 9355;
const chrome = spawn(CHROME, ["--headless=new", `--remote-debugging-port=${debugPort}`, "--disable-gpu", "--no-sandbox", "about:blank"], { stdio: "ignore" });

try {
  for (let i = 0; i < 40; i++) {
    try { const r = await fetch(`http://127.0.0.1:${debugPort}/json/version`); if (r.ok) break; } catch {}
    await sleep(150);
  }

  // Warmup
  for (const t of targets) {
    await runSinglePass(debugPort, `http://127.0.0.1:${servers[t.key].port}/`);
  }

  // 3 interleaved rounds (rotated)
  const rawRuns = { classic: [], compiler: [], oldNat: [], newNat: [] };
  for (let r = 0; r < 3; r++) {
    const order = r % 2 === 0 ? targets : [...targets].reverse();
    for (const t of order) {
      rawRuns[t.key].push(await runSinglePass(debugPort, `http://127.0.0.1:${servers[t.key].port}/`));
    }
  }

  const agg = (runs) => ({
    phases: runs[0].phases.map((p, i) => ({
      name: p.name,
      scriptMs: median(runs.map((x) => x.phases[i].scriptMs)),
      layoutMs: median(runs.map((x) => x.phases[i].layoutMs)),
      check: p.check,
    })),
    totalScriptMs: median(runs.map((x) => x.totalScriptMs)),
    totalLayoutMs: median(runs.map((x) => x.totalLayoutMs)),
    peakMB: median(runs.map((x) => x.peakMB)),
    mountedHeap: median(runs.map((x) => x.memMounted.heapMB)),
    postHeap: median(runs.map((x) => x.memPost.heapMB)),
    mountedNodes: median(runs.map((x) => x.memMounted.blinkNodes)),
    postNodes: median(runs.map((x) => x.memPost.blinkNodes)),
    baseNodes: median(runs.map((x) => x.memBaseline.blinkNodes)),
  });

  const R = {
    classic: agg(rawRuns.classic),
    compiler: agg(rawRuns.compiler),
    oldNat: agg(rawRuns.oldNat),
    newNat: agg(rawRuns.newNat),
  };

  console.log("\n=== 4-WAY REAL-WORLD STRESS BENCHMARK (Chrome 159 CDP, Median of 3 Interleaved Runs) ===");
  const phaseTable = R.classic.phases.map((cp, i) => {
    const rp = R.compiler.phases[i];
    const op = R.oldNat.phases[i];
    const np = R.newNat.phases[i];
    const parity = cp.check === rp.check && cp.check === op.check && cp.check === np.check ? "PASS" : "DIFF";
    if (parity === "DIFF") {
      console.log(`  [DIFF] ${cp.name}:\n    classic : ${cp.check}\n    compiler: ${rp.check}\n    oldNat  : ${op.check}\n    newNat  : ${np.check}`);
    }
    return {
      Phase: cp.name,
      "Classic": cp.scriptMs + " ms",
      "R-Comp": rp.scriptMs + " ms",
      "Old nat": op.scriptMs + " ms",
      "New nat": np.scriptMs + " ms",
      "New vs Classic": (cp.scriptMs / Math.max(0.01, np.scriptMs)).toFixed(2) + "x",
      "New vs Old": (op.scriptMs / Math.max(0.01, np.scriptMs)).toFixed(2) + "x",
      Parity: parity,
    };
  });
  phaseTable.push({
    Phase: "TOTAL V8 ScriptDuration",
    "Classic": R.classic.totalScriptMs + " ms",
    "R-Comp": R.compiler.totalScriptMs + " ms",
    "Old nat": R.oldNat.totalScriptMs + " ms",
    "New nat": R.newNat.totalScriptMs + " ms",
    "New vs Classic": (R.classic.totalScriptMs / Math.max(0.01, R.newNat.totalScriptMs)).toFixed(2) + "x",
    "New vs Old": (R.oldNat.totalScriptMs / Math.max(0.01, R.newNat.totalScriptMs)).toFixed(2) + "x",
    Parity: phaseTable.every((x) => x.Parity === "PASS") ? "6/6" : "DIFF",
  });
  phaseTable.push({
    Phase: "TOTAL Layout + RecalcStyle",
    "Classic": R.classic.totalLayoutMs + " ms",
    "R-Comp": R.compiler.totalLayoutMs + " ms",
    "Old nat": R.oldNat.totalLayoutMs + " ms",
    "New nat": R.newNat.totalLayoutMs + " ms",
    "New vs Classic": (R.classic.totalLayoutMs / Math.max(0.01, R.newNat.totalLayoutMs)).toFixed(2) + "x",
    "New vs Old": (R.oldNat.totalLayoutMs / Math.max(0.01, R.newNat.totalLayoutMs)).toFixed(2) + "x",
    Parity: "-",
  });
  console.table(phaseTable);

  const bundles = {};
  for (const t of targets) bundles[t.key] = measureBundle(t.dir);

  console.log("\n=== MEMORY, BLINK DOM & BUNDLE SIZE ===");
  console.table([
    { Metric: "Peak Working Heap (MB)", Classic: R.classic.peakMB, "R-Comp": R.compiler.peakMB, "Old nat": R.oldNat.peakMB, "New nat": R.newNat.peakMB },
    { Metric: "Post-Unmount Heap (GC, MB)", Classic: R.classic.postHeap, "R-Comp": R.compiler.postHeap, "Old nat": R.oldNat.postHeap, "New nat": R.newNat.postHeap },
    { Metric: "Mounted Blink DOM Nodes", Classic: R.classic.mountedNodes, "R-Comp": R.compiler.mountedNodes, "Old nat": R.oldNat.mountedNodes, "New nat": R.newNat.mountedNodes },
    { Metric: "Post-Unmount Blink DOM (GC)", Classic: R.classic.postNodes, "R-Comp": R.compiler.postNodes, "Old nat": R.oldNat.postNodes, "New nat": R.newNat.postNodes },
    { Metric: "Blink DOM Leak (Post - Base)", Classic: R.classic.postNodes - R.classic.baseNodes, "R-Comp": R.compiler.postNodes - R.compiler.baseNodes, "Old nat": R.oldNat.postNodes - R.oldNat.baseNodes, "New nat": R.newNat.postNodes - R.newNat.baseNodes },
    { Metric: "Client JS Raw / Gzip (KB)", Classic: `${bundles.classic.rawKB}/${bundles.classic.gzipKB}`, "R-Comp": `${bundles.compiler.rawKB}/${bundles.compiler.gzipKB}`, "Old nat": `${bundles.oldNat.rawKB}/${bundles.oldNat.gzipKB}`, "New nat": `${bundles.newNat.rawKB}/${bundles.newNat.gzipKB}` },
  ]);

  fs.writeFileSync(path.join(DIR, "results.json"), JSON.stringify({ generatedAt: new Date().toISOString(), R, bundles }, null, 2));
} finally {
  try { chrome.kill(); } catch {}
  for (const t of targets) servers[t.key].srv.close();
}
