"use client";
import {
  Activity,
  Component,
  Profiler,
  PureComponent,
  Suspense,
  createContext,
  startTransition,
  use,
  useActionState,
  useCallback,
  useContext,
  useDebugValue,
  useDeferredValue,
  useEffect,
  useEffectEvent,
  useId,
  useImperativeHandle,
  useInsertionEffect,
  useLayoutEffect,
  useMemo,
  useOptimistic,
  useReducer,
  useRef,
  useState,
  useSyncExternalStore,
  useTransition,
  type ReactNode,
  type Ref,
} from "react";
import { flushSync, prefetchDNS, preload, requestFormReset, useFormStatus } from "react-dom";

// ============================================================================
// React 19 All-20-Primitives Adversarial Gauntlet (~420 live components)
// Identical un-memoized source compiled by:
//   1. Classic React 19 (Vite)
//   2. React 19 + React Compiler (babel-plugin-react-compiler)
//   3. Native Next (ncc Bitmask AOT)
// ============================================================================

interface GauntletMetrics {
  insertionMounts: number;
  insertionCleanups: number;
  layoutMounts: number;
  layoutCleanups: number;
  effectMounts: number;
  effectCleanups: number;
  refMounts: number;
  refCleanups: number;
  storeSubs: number;
  storeUnsubs: number;
  imperativeProbes: number;
  eventSamples: number;
}

declare global {
  interface Window {
    __gauntlet?: GauntletMetrics;
  }
}

function getM(): GauntletMetrics {
  if (typeof window === "undefined") {
    return {
      insertionMounts: 0,
      insertionCleanups: 0,
      layoutMounts: 0,
      layoutCleanups: 0,
      effectMounts: 0,
      effectCleanups: 0,
      refMounts: 0,
      refCleanups: 0,
      storeSubs: 0,
      storeUnsubs: 0,
      imperativeProbes: 0,
      eventSamples: 0,
    };
  }
  if (!window.__gauntlet) {
    window.__gauntlet = {
      insertionMounts: 0,
      insertionCleanups: 0,
      layoutMounts: 0,
      layoutCleanups: 0,
      effectMounts: 0,
      effectCleanups: 0,
      refMounts: 0,
      refCleanups: 0,
      storeSubs: 0,
      storeUnsubs: 0,
      imperativeProbes: 0,
      eventSamples: 0,
    };
  }
  return window.__gauntlet;
}

// --- External Store for 120 useSyncExternalStore subscribers ---
let extTick = 0;
let extPrice = 1000;
const extListeners = new Set<() => void>();

function emitExternalTick() {
  extTick++;
  extPrice = 1000 + ((extTick * 37) % 400);
  extListeners.forEach((fn) => fn());
}

function resetExternalStore() {
  extTick = 0;
  extPrice = 1000;
}

function subscribeExt(cb: () => void) {
  getM().storeSubs++;
  extListeners.add(cb);
  return () => {
    getM().storeUnsubs++;
    extListeners.delete(cb);
  };
}

function getExtTick() {
  return extTick;
}

function getExtPrice() {
  return extPrice;
}

// --- Contexts ---
const ThemeCtx = createContext<{ accent: string; mode: string }>({
  accent: "cobalt",
  mode: "dark",
});
const DensityCtx = createContext<number>(1);
const FeatureCtx = createContext<string>("default-feat");

// --- Static dataset (180 rows) ---
interface GridRowData {
  id: number;
  label: string;
  group: number;
  base: number;
}

const ROWS: GridRowData[] = Array.from({ length: 180 }, (_, i) => ({
  id: i + 1,
  label: `node-${String(i + 1).padStart(3, "0")}-${["alpha", "beta", "gamma", "delta"][i % 4]}`,
  group: i % 4,
  base: ((i * 73 + 19) % 500) + 10,
}));

const CONSUMER_IDS = Array.from({ length: 40 }, (_, i) => i);
const TICKER_IDS = Array.from({ length: 120 }, (_, i) => i);
const PANEL_IDS = Array.from({ length: 24 }, (_, i) => i);

const ACCENTS = ["cobalt", "emerald", "amber", "rose", "violet"];

// --- Custom Hook exercising useDebugValue ---
function useTaggedValue<T>(label: string, value: T): T {
  useDebugValue(value, (v) => `${label}:${String(v)}`);
  return value;
}

function DebugTagBadge({ accent }: { accent: string }) {
  const tagged = useTaggedValue("accent", accent);
  return <span id="g-debug-tag" data-tag={tagged}>{tagged}</span>;
}

// --- 1. Deep Context Consumers (80 total: 40 outer + 40 shadowed inner) ---
function AccentConsumer({ idx }: { idx: number }) {
  const { accent } = useContext(ThemeCtx);
  const density = useContext(DensityCtx);
  const uid = useId();
  useEffect(() => {
    getM().effectMounts++;
    return () => {
      getM().effectCleanups++;
    };
  }, [accent]);
  return (
    <span data-uid={uid} data-idx={idx}>
      {`${accent[0]}${density}`}
    </span>
  );
}

// --- 2. High-Frequency External Store Subscribers (120 components) ---
function TickerCell({ idx }: { idx: number }) {
  const tick = useSyncExternalStore(subscribeExt, getExtTick, getExtTick);
  const price = useSyncExternalStore(subscribeExt, getExtPrice, getExtPrice);
  const derived = (price + idx * 3) % 997;
  return <span data-ticker={idx}>{`${tick}:${derived}`}</span>;
}

// --- 3. Imperative Inspector Panel (24 components using useImperativeHandle + useRef + useLayoutEffect) ---
export interface InspectorHandle {
  probe: () => number;
}

function InspectorPanel({
  idx,
  weight,
  ref,
}: {
  idx: number;
  weight: number;
  ref?: Ref<InspectorHandle>;
}) {
  const boxRef = useRef<HTMLDivElement | null>(null);
  const [clamped, setClamped] = useState(0);

  useLayoutEffect(() => {
    getM().layoutMounts++;
    const next = Math.min(200, (weight + idx) * 3);
    setClamped(next);
    return () => {
      getM().layoutCleanups++;
    };
  }, [weight, idx]);

  useImperativeHandle(
    ref,
    () => ({
      probe() {
        getM().imperativeProbes++;
        return clamped + (boxRef.current ? 1 : 0);
      },
    }),
    [clamped]
  );

  return (
    <div ref={boxRef} data-inspector={idx}>
      {clamped}
    </div>
  );
}

// --- 4. Grid Row (180 components using useCallback prop + React 19 ref cleanup + useId) ---
function GridRow({
  row,
  selected,
  weight,
  onSelect,
}: {
  row: GridRowData;
  selected: boolean;
  weight: number;
  onSelect: (id: number) => void;
}) {
  const uid = useId();
  const cbRef = useRef((el: HTMLDivElement | null) => {
    if (el) {
      getM().refMounts++;
      return () => {
        getM().refCleanups++;
      };
    }
  });
  return (
    <div
      ref={cbRef.current}
      data-row={row.id}
      data-uid={uid}
      data-sel={selected ? "1" : "0"}
      onClick={() => onSelect(row.id)}
    >
      {`${row.label}:${row.base * weight}`}
    </div>
  );
}

// --- 5. Deferred Heavy Filter View (useDeferredValue) ---
function DeferredList({ query }: { query: string }) {
  const deferredQuery = useDeferredValue(query, "");
  const count = useMemo(() => {
    let n = 0;
    const q = deferredQuery.toLowerCase();
    for (let i = 0; i < ROWS.length; i++) {
      if (!q || ROWS[i].label.includes(q)) n++;
    }
    return n;
  }, [deferredQuery]);
  return (
    <span id="g-deferred-out">{`q=${deferredQuery}|matches=${count}`}</span>
  );
}

// --- 6. Optimistic + Transition Bar (useTransition + useOptimistic) ---
function OptimisticBar() {
  const [committed, setCommitted] = useState("v0");
  const [optimistic, setOptimistic] = useOptimistic(committed);
  const [isPending, startTr] = useTransition();

  return (
    <div>
      <span id="g-opt-out">{`val=${optimistic}|pending=${isPending}`}</span>
      <button
        id="g-opt-commit"
        type="button"
        onClick={() => {
          startTr(async () => {
            setOptimistic("v1-opt");
            await new Promise((r) => setTimeout(r, 25));
            setCommitted("v1-done");
          });
        }}
      >
        Commit Optimistic
      </button>
      <button
        id="g-opt-revert"
        type="button"
        onClick={() => {
          startTr(async () => {
            setOptimistic("v2-temp");
            await new Promise((r) => setTimeout(r, 25));
          });
        }}
      >
        Revert Optimistic
      </button>
    </div>
  );
}

// --- 7. Form Action + useActionState + useFormStatus ---
function FormPendingIndicator() {
  const { pending } = useFormStatus();
  return <span id="g-form-status">{`formPending=${pending}`}</span>;
}

function ActionFormPanel() {
  const [state, formAction, isPending] = useActionState(
    async (prev: string, fd: FormData) => {
      const tag = String(fd.get("tag") || "");
      await new Promise((r) => setTimeout(r, 20));
      return `${prev}>${tag}`;
    },
    "S0"
  );

  return (
    <div>
      <span id="g-action-out">{`state=${state}|pending=${isPending}`}</span>
      <form id="g-action-form" action={formAction}>
        <input name="tag" defaultValue="F1" />
        <button id="g-action-submit" type="submit">
          Submit Form
        </button>
        <FormPendingIndicator />
      </form>
      <button
        id="g-action-fifo"
        type="button"
        onClick={() => {
          startTransition(() => {
            const fd1 = new FormData();
            fd1.set("tag", "Q1");
            const fd2 = new FormData();
            fd2.set("tag", "Q2");
            formAction(fd1);
            formAction(fd2);
          });
        }}
      >
        Enqueue FIFO
      </button>
    </div>
  );
}

// --- 8. use(Context) + use(Promise) with <Suspense> & <ErrorBoundary> ---
function ConditionalUseCtx({ active }: { active: boolean }) {
  const val = active ? use(FeatureCtx) : "inactive";
  return <span id="g-use-ctx">{val}</span>;
}

function PromiseBox({ p, id }: { p: Promise<string>; id: string }) {
  const val = use(p);
  return <span id={id}>{val}</span>;
}

class GauntletErrorBoundary extends Component<
  { children: ReactNode },
  { error: Error | null }
> {
  state: { error: Error | null } = { error: null };
  static getDerivedStateFromError(error: Error) {
    return { error };
  }
  render() {
    if (this.state.error) {
      return <span id="g-use-err">{`caught:${this.state.error.message}`}</span>;
    }
    return this.props.children;
  }
}

// --- 9. Phase 1 Full React 19.1/19.2 Features: Custom Hooks, Early Returns, Activity, flushSync, Custom Elements, Head Hoisting, Preloading, PureComponent, Profiler ---
if (typeof window !== "undefined" && typeof customElements !== "undefined" && !customElements.get("g-badge")) {
  class GBadge extends HTMLElement {
    _meta: any = null;
    get meta() { return this._meta; }
    set meta(v: any) {
      this._meta = v;
      this.textContent = v && typeof v === "object" ? `ce:${v.tier}` : String(v);
    }
  }
  customElements.define("g-badge", GBadge);
}

function useGauntletToggle(initial = false) {
  const [on, setOn] = useState(initial);
  const flip = useCallback(() => setOn((v) => !v), []);
  return [on, flip] as const;
}

function useGauntletCounter(start = 0, step = 1) {
  const [n, setN] = useState(start);
  const inc = useCallback(() => setN((v) => v + step), [step]);
  return { n, inc };
}

function GuardedBanner({ mode }: { mode: string }) {
  const [hits, setHits] = useState(0);
  if (mode === "hidden") return null;
  if (mode === "compact") return <span id="g-er-out">compact</span>;
  return (
    <button id="g-er-out" type="button" onClick={() => setHits((h) => h + 1)}>
      {`full:${hits}`}
    </button>
  );
}

function ActivityPanel() {
  const [saved, setSaved] = useState(0);
  useEffect(() => {
    getM().effectMounts++;
    return () => {
      getM().effectCleanups++;
    };
  }, []);
  return (
    <div id="g-act-panel" style={{ display: "inline-block" }}>
      <span id="g-act-count">{`act=${saved}`}</span>
      <button id="g-act-inc" type="button" onClick={() => setSaved((v) => v + 1)}>
        Act+1
      </button>
      <input id="g-act-input" defaultValue="" />
    </div>
  );
}

class PureBanner extends PureComponent<{ tag: string }> {
  renders = 0;
  render() {
    this.renders++;
    return <span id="g-pure-out">{`${this.props.tag}#${this.renders}`}</span>;
  }
}

function Phase1FeaturesPanel({ step }: { step: number }) {
  const [flag, flipFlag] = useGauntletToggle(false);
  const { n, inc } = useGauntletCounter(5, step);
  const [erMode, setErMode] = useState("compact");
  const [actMode, setActMode] = useState<"visible" | "hidden">("visible");
  const [syncN, setSyncN] = useState(0);
  const [syncProbe, setSyncProbe] = useState("");
  const syncElRef = useRef<HTMLSpanElement | null>(null);
  const [ceEv, setCeEv] = useState("none");
  const [overrideRes, setOverrideRes] = useState("none");
  const [showMeta, setShowMeta] = useState(true);
  const GTag: any = "g-badge";

  return (
    <div id="g-p1-panel">
      {showMeta && <meta name="g-hoisted-meta" content="ok" />}
      <span id="g-ch-out">{`flag=${flag}|n=${n}`}</span>
      <button id="g-ch-flip" type="button" onClick={flipFlag}>Flip</button>
      <button id="g-ch-inc" type="button" onClick={inc}>Inc</button>

      <button id="g-er-full" type="button" onClick={() => setErMode("full")}>ER Full</button>
      <button id="g-er-hide" type="button" onClick={() => setErMode("hidden")}>ER Hide</button>
      <GuardedBanner mode={erMode} />

      <button id="g-act-toggle" type="button" onClick={() => setActMode((m) => (m === "visible" ? "hidden" : "visible"))}>
        Toggle Act
      </button>
      <Activity mode={actMode}>
        <ActivityPanel />
      </Activity>

      <span id="g-sync-val" ref={syncElRef}>{`s=${syncN}`}</span>
      <span id="g-sync-probe">{syncProbe}</span>
      <button
        id="g-sync-btn"
        type="button"
        onClick={() => {
          flushSync(() => setSyncN((v) => v + 1));
          setSyncProbe(syncElRef.current?.textContent || "");
        }}
      >
        Sync
      </button>

      <form
        id="g-fa-form"
        action={async () => {
          setOverrideRes("primary");
        }}
      >
        <input id="g-fa-input" name="v" defaultValue="" />
        <button
          id="g-fa-override"
          type="submit"
          formAction={async (fd: FormData) => {
            setOverrideRes(`ov:${String(fd.get("v") || "")}`);
          }}
        >
          Override
        </button>
      </form>
      <span id="g-fa-res">{overrideRes}</span>

      <form
        id="g-rfr-form"
        onSubmit={(e) => {
          e.preventDefault();
          const form = e.currentTarget;
          startTransition(async () => {
            await new Promise((r) => setTimeout(r, 15));
            requestFormReset(form);
          });
        }}
      >
        <input id="g-rfr-input" name="r" defaultValue="r0" />
        <button id="g-rfr-btn" type="submit">RFR</button>
      </form>

      <button
        id="g-preload-btn"
        type="button"
        onClick={() => {
          prefetchDNS("https://dns.gauntlet.example");
          preload("https://cdn.gauntlet.example/a.woff2", { as: "font", crossOrigin: "anonymous" });
          setShowMeta(false);
        }}
      >
        Preload + Unmount Meta
      </button>

      <GTag id="g-ce" meta={{ tier: "pro" }} onPing={(e: any) => setCeEv(`p:${e.detail}`)} />
      <span id="g-ce-ev">{ceEv}</span>

      <Profiler id="g-prof" onRender={() => {}}>
        <PureBanner tag="pure" />
      </Profiler>
    </div>
  );
}

// --- Reducer for Complex Ledger State ---
interface LedgerState {
  filterGroup: number; // -1 = all, 0..3
  sortDesc: boolean;
  weight: number;
  selectedId: number;
  revision: number;
}

type LedgerAction =
  | { type: "cycle" }
  | { type: "select"; id: number };

function ledgerReducer(state: LedgerState, action: LedgerAction): LedgerState {
  if (action.type === "select") {
    return { ...state, selectedId: action.id };
  }
  const nextRev = state.revision + 1;
  return {
    filterGroup: (nextRev % 5) - 1,
    sortDesc: nextRev % 2 === 1,
    weight: (nextRev % 7) + 1,
    selectedId: (nextRev % 180) + 1,
    revision: nextRev,
  };
}

// --- Main Gauntlet Workspace (~420 components) ---
function GauntletWorkspace() {
  const [liveTick, setLiveTick] = useState(0);
  const [accentIdx, setAccentIdx] = useState(0);
  const [density, setDensity] = useState(1);
  const [query, setQuery] = useState("");
  const [useCtxOn, setUseCtxOn] = useState(false);
  const [okProm, setOkProm] = useState<Promise<string> | null>(null);
  const [errProm, setErrProm] = useState<Promise<string> | null>(null);
  const [probeSum, setProbeSum] = useState(0);
  const [eventTick, setEventTick] = useState(0);

  const [ledger, dispatch] = useReducer(ledgerReducer, {
    filterGroup: -1,
    sortDesc: false,
    weight: 1,
    selectedId: 1,
    revision: 0,
  });

  const accent = ACCENTS[accentIdx % ACCENTS.length];
  const themeVal = useMemo(
    () => ({ accent, mode: accentIdx % 2 === 0 ? "dark" : "light" }),
    [accent, accentIdx]
  );
  const shadowTheme = useMemo(
    () => ({ accent: `${accent}-inner`, mode: "shadow" }),
    [accent]
  );

  // useInsertionEffect: dynamic CSS injection & cleanup
  useInsertionEffect(() => {
    getM().insertionMounts++;
    const style = document.createElement("style");
    style.setAttribute("data-gauntlet-accent", accent);
    style.textContent = `[data-gauntlet-root]{--g-accent:${accent};}`;
    document.head.appendChild(style);
    return () => {
      getM().insertionCleanups++;
      style.remove();
    };
  }, [accent]);

  // useEffectEvent: reads latest liveTick & ledger.revision without re-subscribing
  const sampleTelemetry = useEffectEvent(() => {
    getM().eventSamples++;
    return liveTick + ledger.revision;
  });

  useEffect(() => {
    sampleTelemetry();
  }, [eventTick]);

  // Heavy multi-stage useMemo pipeline: filter -> sort -> aggregate
  const visibleRows = useMemo(() => {
    const filtered =
      ledger.filterGroup < 0
        ? ROWS.slice()
        : ROWS.filter((r) => r.group === ledger.filterGroup);
    filtered.sort((a, b) =>
      ledger.sortDesc ? b.base - a.base : a.base - b.base
    );
    return filtered;
  }, [ledger.filterGroup, ledger.sortDesc]);

  const aggregateTotal = useMemo(() => {
    let sum = 0;
    for (let i = 0; i < visibleRows.length; i++) {
      sum += visibleRows[i].base * ledger.weight;
    }
    return sum;
  }, [visibleRows, ledger.weight]);

  const onSelectRow = useCallback((id: number) => {
    dispatch({ type: "select", id });
  }, []);

  const inspectorRefs = useRef<(InspectorHandle | null)[]>([]);
  const runProbes = useCallback(() => {
    let total = 0;
    for (let i = 0; i < PANEL_IDS.length; i++) {
      const h = inspectorRefs.current[i];
      if (h) total += h.probe();
    }
    setProbeSum(total);
  }, []);

  return (
    <div id="gauntlet-root" data-gauntlet-root="">
      <div id="g-status">
        {`tick=${liveTick}|ext=${extTick}|rev=${ledger.revision}|rows=${visibleRows.length}|agg=${aggregateTotal}|acc=${accent}|den=${density}|probe=${probeSum}`}
      </div>
      <DebugTagBadge accent={accent} />

      {/* Benchmark control buttons */}
      <div>
        <button
          id="g-btn-storm"
          type="button"
          onClick={() => {
            emitExternalTick();
            setLiveTick((t) => t + 1);
          }}
        >
          Storm Tick
        </button>
        <button
          id="g-btn-grid"
          type="button"
          onClick={() => {
            dispatch({ type: "cycle" });
            runProbes();
          }}
        >
          Grid + Ledger + Probe
        </button>
        <button
          id="g-btn-ctx"
          type="button"
          onClick={() => {
            setAccentIdx((a) => a + 1);
            setDensity((d) => (d % 3) + 1);
          }}
        >
          Context + Insertion Cascade
        </button>
        <button
          id="g-btn-event"
          type="button"
          onClick={() => setEventTick((e) => e + 1)}
        >
          Event Sample
        </button>
        <button
          id="g-btn-defer"
          type="button"
          onClick={() =>
            setQuery((q) =>
              q === "alpha"
                ? "beta"
                : q === "beta"
                ? "gamma"
                : q === "gamma"
                ? "delta"
                : "alpha"
            )
          }
        >
          Defer Query
        </button>
        <button
          id="g-btn-use-ctx"
          type="button"
          onClick={() => setUseCtxOn((v) => !v)}
        >
          Toggle use(Ctx)
        </button>
        <button
          id="g-btn-use-ok"
          type="button"
          onClick={() =>
            setOkProm(
              new Promise<string>((r) =>
                setTimeout(() => r("prom-resolved"), 25)
              )
            )
          }
        >
          Load use(Promise)
        </button>
        <button
          id="g-btn-use-err"
          type="button"
          onClick={() =>
            setErrProm(
              new Promise<string>((_, rej) =>
                setTimeout(() => rej(new Error("prom-fail")), 25)
              )
            )
          }
        >
          Reject use(Promise)
        </button>
      </div>

      {/* Concurrent, Optimistic, Form Actions, and use() */}
      <DeferredList query={query} />
      <OptimisticBar />
      <ActionFormPanel />
      <Phase1FeaturesPanel step={ledger.weight} />

      <FeatureCtx.Provider value="feat-active">
        <ConditionalUseCtx active={useCtxOn} />
      </FeatureCtx.Provider>

      {okProm && (
        <Suspense fallback={<span id="g-use-ok">loading-ok...</span>}>
          <PromiseBox p={okProm} id="g-use-ok" />
        </Suspense>
      )}

      {errProm && (
        <GauntletErrorBoundary>
          <Suspense fallback={<span id="g-use-err">loading-err...</span>}>
            <PromiseBox p={errProm} id="g-use-err" />
          </Suspense>
        </GauntletErrorBoundary>
      )}

      {/* 80 Deep Context Consumers (40 outer + 40 shadowed) */}
      <ThemeCtx.Provider value={themeVal}>
        <DensityCtx.Provider value={density}>
          <div id="g-ctx-outer">
            {CONSUMER_IDS.map((i) => (
              <AccentConsumer key={i} idx={i} />
            ))}
          </div>
          <ThemeCtx.Provider value={shadowTheme}>
            <div id="g-ctx-inner">
              {CONSUMER_IDS.map((i) => (
                <AccentConsumer key={i} idx={i + 40} />
              ))}
            </div>
          </ThemeCtx.Provider>
        </DensityCtx.Provider>
      </ThemeCtx.Provider>

      {/* 120 External Store Tickers */}
      <div id="g-tickers">
        {TICKER_IDS.map((i) => (
          <TickerCell key={i} idx={i} />
        ))}
      </div>

      {/* 24 Imperative Inspector Panels */}
      <div id="g-inspectors">
        {PANEL_IDS.map((i) => (
          <InspectorPanel
            key={i}
            idx={i}
            weight={ledger.weight}
            ref={(el) => {
              inspectorRefs.current[i] = el;
            }}
          />
        ))}
      </div>

      {/* 180-Row Data Grid */}
      <div id="g-grid">
        {visibleRows.map((row) => (
          <GridRow
            key={row.id}
            row={row}
            selected={row.id === ledger.selectedId}
            weight={ledger.weight}
            onSelect={onSelectRow}
          />
        ))}
      </div>
    </div>
  );
}

export default function GauntletApp() {
  const [mounted, setMounted] = useState(false);

  return (
    <main style={{ fontFamily: "system-ui, sans-serif", padding: 12 }}>
      <h1>React 19 All-20-Primitives Gauntlet</h1>
      <button
        id="g-toggle-mount"
        type="button"
        onClick={() => {
          if (!mounted) {
            resetExternalStore();
            if (typeof window !== "undefined") {
              window.__gauntlet = undefined;
            }
          }
          setMounted((m) => !m);
        }}
      >
        {mounted ? "Unmount Gauntlet" : "Mount Gauntlet"}
      </button>
      {mounted && <GauntletWorkspace />}
    </main>
  );
}
