"use client";
import { useState, useMemo } from "react";

export default function Counter({ step = 2 }: { step?: number }) {
  const [count, setCount] = useState(0);
  const doubled = useMemo(() => count * 2, [count]);
  const squared = useMemo(() => count * count, [count]);

  return (
    <div className="card">
      <h2>Reactive Telemetry</h2>
      <p className="muted">Fine-grained signal updates with derived memo metrics.</p>
      <div className="stat-row">
        <div className="stat-pill">
          <span>Count</span>
          <strong>{count}</strong>
        </div>
        <div className="stat-pill">
          <span>Doubled</span>
          <strong>{doubled}</strong>
        </div>
        <div className="stat-pill">
          <span>Squared</span>
          <strong>{squared}</strong>
        </div>
      </div>
      <div className="btn-row">
        <button className="primary" onClick={() => setCount((c) => c + step)}>
          +{step}
        </button>
        <button onClick={() => setCount((c) => c - step)}>-{step}</button>
        <button onClick={() => setCount(0)}>Reset</button>
      </div>
    </div>
  );
}
