# React 19 All-20-Primitives Adversarial Gauntlet Benchmark

A fully reproducible, 1-command stress benchmark comparing **identical un-memoized React 19 source code** (`src/GauntletApp.tsx`, zero `React.memo`) across three engines:

1. **Classic React 19** (Vite production build)
2. **React 19 + React Compiler** (`babel-plugin-react-compiler`)
3. **Native Next (`nat`)** (Bitmask AOT compiler)

## What It Exercises (~420 Live Components)
Every single one of the **19 React 19 hooks + `use(Context | Promise)`**:
- `useState`, `useEffect`, `useMemo`, `useContext`, `useRef`, `useCallback`
- `useReducer`, `useLayoutEffect`, `useInsertionEffect`, `useImperativeHandle`
- `useId`, `useDebugValue`, `useEffectEvent`, `useSyncExternalStore`
- `useTransition`, `useDeferredValue`, `useOptimistic`
- `useActionState`, `useFormStatus`, `use(Context)`, `use(Promise)` (fulfilled via `<Suspense>` + rejected via `<ErrorBoundary>`)

## Stress Phases
0. **Initial Mount (~420 components)** — 80 deep `useContext` consumers (with nested Provider shadowing), 120 `useSyncExternalStore` tickers, 180-row grid with callback refs + `useId`, 24 `useImperativeHandle` + `useLayoutEffect` inspector panels, dynamic `useInsertionEffect` `<style>`, `useReducer` ledger, and concurrent/form/promise primitives.
1. **Store + Telemetry Storm (500×)** — Rapid `useSyncExternalStore` fan-out (120 subscribers) + root `useState` live telemetry ticks.
2. **Grid / Reducer / Imperative Churn (150×)** — `useReducer` ledger dispatches + 180-row `useMemo` filter/sort/aggregate pipeline + synchronous `useImperativeHandle` `probe()` calls + `useLayoutEffect` clamping.
3. **Context + Insertion Cascade (150×)** — `ThemeCtx` + `DensityCtx` fan-out across 80 deep consumers + 150 dynamic `<style>` injections/cleanups via `useInsertionEffect` + `useEffectEvent` sampling.
4. **Concurrent Transitions + Deferred Filtering + Optimistic UI (60×)** — 60 rapid `useDeferredValue` keystroke bursts + `useTransition` async commit & rollback flows driving `useOptimistic`.
5. **Form Actions + `use(Context | Promise)`** — `<form action={formAction}>` + sequential FIFO `useActionState` queue + `useFormStatus().pending` + conditional `use(Context)` + `use(Promise)` fulfilled/rejected boundaries.
6. **Full Unmount & Forced-GC Leak Audit** — Unmounts the entire tree, asserts 100% symmetric mount/cleanup counts across every hook, forces V8 GC via CDP `HeapProfiler.collectGarbage`, and measures exact retained heap & leak delta.

## How to Reproduce

From the repository root:

```bash
# 1. Build nat (if not already built)
go build -o nat ./cmd/nat

# 2. Install benchmark dependencies & run (1 warmup + 3-run median in Headless Chrome CDP)
cd benchmarks/react19-gauntlet
npm install
npm run bench
```

Results are printed to the terminal and written to `benchmarks/react19-gauntlet/results.json`.
