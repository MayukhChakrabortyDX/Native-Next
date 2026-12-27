"use client";
import { useState, useMemo, useDeferredValue, useEffect, createContext, useContext } from "react";
import { useTableModel, useFormModel, type TableRowItem } from "./hooks/externalHooks";

// Shared telemetry context (for mixed-card tests)
const WorkspaceCtx = createContext<{ mode: string; multiplier: number }>({ mode: "prod", multiplier: 1 });

// --- Stateful Badge child (tests zero state stealing inside mixed HTML + Component cards) ---
function StatefulBadge({ status, tone }: { status: string; tone: string }) {
  const [clicks, setClicks] = useState(0);
  useEffect(() => {
    const w = window as any;
    w.__rw = w.__rw || { badgeMounts: 0, badgeCleanups: 0, alertMounts: 0, alertCleanups: 0 };
    w.__rw.badgeMounts++;
    return () => {
      w.__rw.badgeCleanups++;
    };
  }, []);
  return (
    <button
      type="button"
      data-badge-btn="1"
      className={`badge-${tone}`}
      onClick={() => setClicks((c) => c + 1)}
    >
      {status}#{clicks}
    </button>
  );
}

// --- Conditional Alert child (mounted/unmounted inside mixed cards) ---
function AlertChip({ label }: { label: string }) {
  const [ack, setAck] = useState(0);
  useEffect(() => {
    const w = window as any;
    w.__rw = w.__rw || { badgeMounts: 0, badgeCleanups: 0, alertMounts: 0, alertCleanups: 0 };
    w.__rw.alertMounts++;
    return () => {
      w.__rw.alertCleanups++;
    };
  }, []);
  return (
    <span data-alert-chip="1" onClick={() => setAck((a) => a + 1)}>
      !{label}:{ack}
    </span>
  );
}

// --- Pure Tier 1 Leaf Action Button ---
function ActionButton({ label, count }: { label: string; count: number }) {
  return (
    <button type="button" data-action-btn="1" className="act-btn">
      {label} ({count})
    </button>
  );
}

// --- Mixed HTML + Stateful Component Dashboard Card (30 cards mounted) ---
function MixedKpiCard({
  idx,
  value,
  status,
  showAlert,
  tick,
}: {
  idx: number;
  value: number;
  status: string;
  showAlert: boolean;
  tick: number;
}) {
  const ws = useContext(WorkspaceCtx);
  const scaled = value * ws.multiplier;
  return (
    <div className="kpi-card" data-kpi={idx}>
      <div className="kpi-head">
        <span className="kpi-title">Metric #{idx}</span>
        <span className="kpi-mode">{ws.mode}</span>
      </div>
      <div className="kpi-body">
        <strong className="kpi-val">${scaled}</strong>
        <span className="kpi-sub">rev:{tick}</span>
      </div>
      <div className="kpi-slots">
        <StatefulBadge status={status} tone={status === "active" ? "ok" : "warn"} />
        <ActionButton label="Inspect" count={idx + (tick % 5)} />
        {showAlert && <AlertChip label={`spike-${idx}`} />}
        <AlertChip label={`sla-${idx}`} />
      </div>
    </div>
  );
}

// --- Form Panel using external third-party-style `useFormModel` + Non-Trailing Early Return ---
function ExternalFormPanel() {
  const form = useFormModel();

  if (!form.valid) {
    return (
      <div id="rw-form-panel" className="form-error">
        <div className="err-head">Validation Failed</div>
        <p className="err-msg">Please fix budget for {form.title}</p>
        <button id="rw-form-valid" type="button" onClick={form.flipValid}>
          Restore
        </button>
      </div>
    );
  }

  // Non-trailing derived locals after early return (very common in real apps!)
  const formatted = `$${form.budget.toLocaleString()}`;
  const tier = form.budget >= 45000 ? "enterprise" : "growth";

  return (
    <div id="rw-form-panel" className={`form-card form-${tier}`}>
      <div className="form-header">
        <h3 id="rw-form-title">{form.title}</h3>
        <span id="rw-form-tier">{tier}</span>
      </div>
      <div className="form-body">
        <div className="form-row">
          <span>Budget:</span>
          <strong id="rw-form-budget">{formatted}</strong>
        </div>
        <div className="form-row">
          <span>Revisions:</span>
          <span id="rw-form-rev">{form.rev}</span>
        </div>
      </div>
      <div className="form-actions">
        <button id="rw-form-bump" type="button" onClick={form.bumpBudget}>
          Bump
        </button>
        <button id="rw-form-valid" type="button" onClick={form.flipValid}>
          Toggle Valid
        </button>
      </div>
    </div>
  );
}

// --- Table Panel using external third-party-style `useTableModel` (150 keyed rows) ---
function ExternalTablePanel() {
  const tbl = useTableModel(150);
  const [opTick, setOpTick] = useState(0);

  const totalRev = useMemo(() => {
    let s = 0;
    for (let i = 0; i < tbl.visibleRows.length; i++) s += tbl.visibleRows[i].revenue;
    return s;
  }, [tbl.visibleRows]);

  return (
    <div id="rw-table-panel" className="table-card">
      <div className="table-toolbar">
        <span id="rw-table-summary">
          rows={tbl.visibleRows.length}|rev={totalRev}|sort={tbl.sortAsc ? "asc" : "desc"}|flt={tbl.onlyActive ? "1" : "0"}
        </span>
        <button
          id="rw-tbl-edit"
          type="button"
          onClick={() => {
            tbl.editCell(opTick);
            setOpTick((t) => t + 1);
          }}
        >
          Edit Cell
        </button>
        <button
          id="rw-tbl-swap"
          type="button"
          onClick={() => {
            tbl.swapTwo(1 + (opTick % 20), 148 - (opTick % 20));
            setOpTick((t) => t + 1);
          }}
        >
          Swap 2
        </button>
        <button id="rw-tbl-rotate" type="button" onClick={tbl.rotateLastToTop}>
          Rotate
        </button>
        <button id="rw-tbl-sort" type="button" onClick={tbl.toggleSort}>
          Sort
        </button>
        <button id="rw-tbl-filter" type="button" onClick={tbl.toggleFilter}>
          Filter
        </button>
      </div>
      <table className="rw-table">
        <thead>
          <tr>
            <th>Code</th>
            <th>Account</th>
            <th>Region</th>
            <th>Status</th>
            <th>Revenue</th>
          </tr>
        </thead>
        <tbody id="rw-tbody">
          {tbl.visibleRows.map((row: TableRowItem) => (
            <tr key={row.id} data-rw-row={row.id} className={`row-${row.status}`}>
              <td>{row.code}</td>
              <td>{row.name}</td>
              <td>{row.region}</td>
              <td>
                <span className="st-pill">{row.status}</span>
              </td>
              <td>${row.revenue}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

// --- Deferred Search List (tests real interactivity under deferred bursts) ---
const CATALOG = Array.from({ length: 600 }, (_, i) => ({
  id: i,
  label: `${["alpha", "beta", "gamma", "delta", "omega"][i % 5]}-item-${i}`,
  score: (i * 17) % 100,
}));

function DeferredSearchPanel() {
  const [query, setQuery] = useState("");
  const [pings, setPings] = useState(0);
  const deferredQuery = useDeferredValue(query);

  const matches = useMemo(() => {
    const q = deferredQuery.trim().toLowerCase();
    if (!q) return CATALOG.slice(0, 20);
    const out: typeof CATALOG = [];
    for (let i = 0; i < CATALOG.length; i++) {
      if (CATALOG[i].label.includes(q)) out.push(CATALOG[i]);
    }
    return out.slice(0, 40);
  }, [deferredQuery]);

  return (
    <div id="rw-search-panel">
      <button
        id="rw-search-step"
        type="button"
        onClick={() => setQuery((q) => (q === "delta" ? "alpha" : q === "alpha" ? "gamma" : "delta"))}
      >
        Step Query
      </button>
      <button id="rw-inp-ping" type="button" onClick={() => setPings((p) => p + 1)}>
        Ping
      </button>
      <span id="rw-search-out">
        q={deferredQuery || "all"}|m={matches.length}|p={pings}
      </span>
      <ul id="rw-search-list">
        {matches.map((m) => (
          <li key={m.id}>
            {m.label}:{m.score}
          </li>
        ))}
      </ul>
    </div>
  );
}

// --- Main Workspace Shell ---
function WorkspaceBody() {
  const [cardTick, setCardTick] = useState(0);
  const [alertMask, setAlertMask] = useState(true);
  const [ctxMode, setCtxMode] = useState("prod");

  const cards = useMemo(() => {
    const arr = [];
    for (let i = 0; i < 30; i++) {
      arr.push({
        idx: i,
        value: 100 + i * 25 + (i % 5 === cardTick % 5 ? cardTick * 10 : 0),
        status: (i + cardTick) % 3 === 0 ? "review" : "active",
        showAlert: i % 2 === 0 ? alertMask : !alertMask,
      });
    }
    return arr;
  }, [cardTick, alertMask]);

  const ctxVal = useMemo(() => ({ mode: ctxMode, multiplier: ctxMode === "prod" ? 1 : 2 }), [ctxMode]);

  return (
    <WorkspaceCtx.Provider value={ctxVal}>
      <div id="rw-workspace">
        <div className="controls">
          <button id="rw-cards-tick" type="button" onClick={() => setCardTick((t) => t + 1)}>
            Tick Cards
          </button>
          <button id="rw-cards-alert" type="button" onClick={() => setAlertMask((a) => !a)}>
            Toggle Alerts
          </button>
          <button id="rw-ctx-flip" type="button" onClick={() => setCtxMode((m) => (m === "prod" ? "stage" : "prod"))}>
            Flip Ctx
          </button>
          <span id="rw-cards-status">
            ct={cardTick}|am={alertMask ? 1 : 0}|cm={ctxMode}
          </span>
        </div>

        <ExternalFormPanel />
        <DeferredSearchPanel />

        <div id="rw-cards-grid">
          {cards.map((c) => (
            <MixedKpiCard
              key={c.idx}
              idx={c.idx}
              value={c.value}
              status={c.status}
              showAlert={c.showAlert}
              tick={cardTick}
            />
          ))}
        </div>

        <ExternalTablePanel />
      </div>
    </WorkspaceCtx.Provider>
  );
}

export function RealWorldStressApp() {
  const [mounted, setMounted] = useState(false);
  return (
    <div id="rw-root">
      <button id="rw-toggle-mount" type="button" onClick={() => setMounted((m) => !m)}>
        {mounted ? "Unmount" : "Mount"}
      </button>
      {mounted && <WorkspaceBody />}
    </div>
  );
}
