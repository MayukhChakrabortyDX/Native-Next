import StatusBadge from "./components/StatusBadge";
import ReducerPanel from "./components/ReducerPanel";

const checks = [
  { id: 1, name: "Qualance Coalescing" },
  { id: 2, name: "Numeric Jump Tables" },
  { id: 3, name: "Server Actions RPC" },
];

export default function HomePage() {
  return (
    <section>
      <h1>Stress Suite <StatusBadge label="READY" /></h1>
      <ul>
        {checks.map((c) => (
          <li key={c.id}>{c.name}</li>
        ))}
      </ul>
      <ReducerPanel />
    </section>
  );
}
