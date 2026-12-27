# Native Next (`nat`) — Empirical Performance Yield Benchmarks (Chrome 159 CDP)

> **Date:** 2026-12-27  
> **Browser:** Chrome `159.0.8154.113` (V8 `15.9.128.73`), COOP/COEP `5µs` timer, CDP `Performance.getMetrics` + `Memory.getDOMCounters` + `Input.dispatchMouseEvent`.

---

## Ranked Performance Yield Matrix (Highest → Lowest ROI)

| Rank | Optimization / API | Area | Measured Yield (Chrome 159 CDP) | Tradeoff / Effort | Verdict |
| :-: | :--- | :--- | :--- | :--- | :--- |
| **1** | **RFC 9842 Compression Dictionary (Brotli)** | Network / Bundle Size | **`-97.4% to -99.0%`** incremental deploy wire bytes (`39.8 KB → 1.0 KB` on `website`, `27.6 KB → 566 B` on `gauntlet`); **`-14.7%` vs Br-11 / `-27.4%` vs Gzip-9** cross-route | Server/edge `Use-As-Dictionary` header + skip chunks `< 500 B` | **SHIP** (in `nat start` / Vercel headers) |
| **2** | **Head/Tail Trimming + LIS in `each()`** *(uncovered in Exp 1!)* | Keyed List Speed & Layout | **`4.8×` faster total `taskMs`** (`17.84ms → 3.71ms`), **`7.4×` faster `styleLayoutMs`** (`10.26ms → 1.38ms`), **`52×` faster `domOpMs`** (`2.60ms → 0.05ms`) on `swap_2_of_1000` (2 moves vs 997) | ~35 lines in `runtime.js` `each()` | **SHIP IMMEDIATELY** |
| **3** | **`WeakRef` + Hybrid `K = 1` + `firstElementChild`** *(Live `react19-gauntlet` E2E)* | Speed + Blink DOM Memory | **`-98.4%` Blink DOM leak eliminated** (`+128 → +2` detached nodes), **`-8.4%` initial mount**, **`-5.1%` total `ScriptDuration`** (`61.78ms → 58.62ms`, `8/8` parity) | `+70 B` gzip (`+0.21%`), ~30 lines across `jsx.go` + `runtime.js` | **SHIP IMMEDIATELY** |
| **4** | **`scheduler.yield()` for `$defer` & large transitions/mounts** | INP / Responsiveness | **`5.95×–9.31×` faster real INP** (`133.1ms → 22.4ms` @250 / `14.3ms` @100), **`1.84×` faster uncontested throughput vs `MessageChannel`** (`64.2ms` vs `118.0ms`), kills `setTimeout(0)` 4ms clamp (**`4,685µs → 5µs`** per yield) | Feature-detect + `MessageChannel` fallback; gate chunking to `>~500` rows | **SHIP** (upgrade `$defer` first!) |
| **5** | **`content-visibility: auto` (long pages) & opt-in OOF `cv: hidden` + CIS** | Layout & Paint | Long page (3k nodes): **`-36%` mount wall, `-46%` Layout, `-59%` RecalcStyle, `-74.5%` `LayoutObjects`**. Opt-in `<Activity>` fast-toggle: **`134.5×` faster warm reveal Layout** (`8.47ms → 0.06ms`), **`3.38×` faster commit** | **Do NOT** replace `<Activity>` default `display: none !important` (breaks React spec `display === "none"` & traps `position: fixed`). Opt-in only. | **OPT-IN ONLY** |
| **6** | **`Element.prototype.moveBefore()`** | Keyed List State | `domOpMs` is `2.5×` faster, **BUT `RecalcStyle` is `1.7×–2.0×` slower**, making total `taskMs` **`4%–19%` SLOWER**! Only wins on preserving `<input>` focus + CSS transitions across moves. | Net **negative** for speed; only useful as opt-in state-preserving move | **DO NOT USE FOR SPEED** |
