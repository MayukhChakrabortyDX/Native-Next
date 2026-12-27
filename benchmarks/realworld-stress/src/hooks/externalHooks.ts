import { useState, useMemo } from "react";

export interface TableRowItem {
  id: number;
  code: string;
  name: string;
  region: string;
  status: "active" | "review" | "paused";
  revenue: number;
}

export function makeInitialRows(n: number): TableRowItem[] {
  const regions = ["US-East", "EU-West", "AP-South", "US-West"];
  const statuses: Array<"active" | "review" | "paused"> = ["active", "review", "paused"];
  const out: TableRowItem[] = [];
  for (let i = 0; i < n; i++) {
    out.push({
      id: i + 1,
      code: `ORD-${1000 + i}`,
      name: `Account ${i + 1}`,
      region: regions[i % regions.length],
      status: statuses[i % statuses.length],
      revenue: 100 + ((i * 37) % 900),
    });
  }
  return out;
}

// Mirrors a third-party table hook (e.g. @tanstack/react-table) living in an external module.
export function useTableModel(initialCount: number) {
  const [rows, setRows] = useState<TableRowItem[]>(() => makeInitialRows(initialCount));
  const [sortAsc, setSortAsc] = useState(true);
  const [onlyActive, setOnlyActive] = useState(false);

  const visibleRows = useMemo(() => {
    const filtered = onlyActive ? rows.filter((r) => r.status === "active") : rows;
    if (sortAsc) return filtered;
    return [...filtered].reverse();
  }, [rows, sortAsc, onlyActive]);

  const editCell = (idx: number) => {
    setRows((prev) => {
      const next = prev.slice();
      const cur = next[idx % next.length];
      next[idx % next.length] = { ...cur, revenue: cur.revenue + 15 };
      return next;
    });
  };

  const swapTwo = (a: number, b: number) => {
    setRows((prev) => {
      const next = prev.slice();
      const ia = a % next.length;
      const ib = b % next.length;
      const tmp = next[ia];
      next[ia] = next[ib];
      next[ib] = tmp;
      return next;
    });
  };

  const rotateLastToTop = () => {
    setRows((prev) => {
      if (prev.length < 2) return prev;
      return [prev[prev.length - 1], ...prev.slice(0, prev.length - 1)];
    });
  };

  const toggleSort = () => setSortAsc((s) => !s);
  const toggleFilter = () => setOnlyActive((f) => !f);

  return { rows, visibleRows, sortAsc, onlyActive, editCell, swapTwo, rotateLastToTop, toggleSort, toggleFilter };
}

// Mirrors a third-party form hook (e.g. react-hook-form) living in an external module.
export function useFormModel() {
  const [title, setTitle] = useState("Q4 Forecast");
  const [budget, setBudget] = useState(42000);
  const [valid, setValid] = useState(true);
  const [rev, setRev] = useState(0);

  const bumpBudget = () => {
    setBudget((b) => b + 250);
    setRev((r) => r + 1);
  };
  const flipValid = () => {
    setValid((v) => !v);
    setTitle((t) => (t === "Q4 Forecast" ? "Q4 Revised" : "Q4 Forecast"));
  };

  return { title, budget, valid, rev, bumpBudget, flipValid };
}
