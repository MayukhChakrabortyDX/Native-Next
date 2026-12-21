import Counter from "./components/Counter";
import TaskBoard from "./components/TaskBoard";

const metrics = [
  { id: 1, label: "Runtime Overhead", value: "0 KB React" },
  { id: 2, label: "Reactivity Model", value: "Plain Signals" },
  { id: 3, label: "Static Loops", value: "Unrolled AOT" },
  { id: 4, label: "Deploy Target", value: "Vercel v3" },
];

const capabilities = [
  { id: 1, text: "Next.js 16.5.3 App Router" },
  { id: 2, text: "Hoisted <template> cloning" },
  { id: 3, text: "Bare Text node updates" },
  { id: 4, text: "Zero-runtime signal objects" },
  { id: 5, text: "Hydration markers <!--$-->" },
  { id: 6, text: "Keyed dynamic list patching" },
];

export default function HomePage() {
  return (
    <section>
      <div className="hero">
        <span className="badge">Next.js 16.5.3 App Router Fixture</span>
        <h1>Pulse Dashboard</h1>
        <p>
          Side-by-side comparison of standard Next.js production output versus
          Native Next (ncc) zero-runtime primitive compilation.
        </p>
      </div>

      <div className="kpi-grid">
        {metrics.map((m) => (
          <div key={m.id} className="kpi-card">
            <p className="kpi-label">{m.label}</p>
            <p className="kpi-value">{m.value}</p>
          </div>
        ))}
      </div>

      <div className="two-col">
        <Counter step={2} />
        <TaskBoard />
      </div>

      <div className="card">
        <h2>Compile-Time Unrolled Capabilities</h2>
        <p className="muted">This entire list is laid out statically inside the template HTML.</p>
        <ul className="feature-list">
          {capabilities.map((c) => (
            <li key={c.id}>{c.text}</li>
          ))}
        </ul>
      </div>
    </section>
  );
}
