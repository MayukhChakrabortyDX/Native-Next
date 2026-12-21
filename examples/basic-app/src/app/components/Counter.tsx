"use client";
import { useState, useMemo } from "react";

export default function Counter({ step = 1 }: { step?: number }) {
  const [count, setCount] = useState(0);
  const doubled = useMemo(() => count * 2, [count]);

  return (
    <div className="card">
      <h2>Counter</h2>
      <p>Count: {count} (doubled: {doubled})</p>
      <button onClick={() => setCount((c) => c + step)}>+{step}</button>
      <button onClick={() => setCount(0)}>Reset</button>
    </div>
  );
}
