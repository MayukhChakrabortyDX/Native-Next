const stages = [
  { id: 1, title: "1. App Router Scanner", detail: "Discovers layouts, pages, dynamic [slug] routes, and route.ts handlers." },
  { id: 2, title: "2. Type Erasure (esbuild Go)", detail: "Strips TypeScript types cleanly while preserving JSX intact." },
  { id: 3, title: "3. Primitive Lowering", detail: "Hoists <template>, unrolls static loops, lowers hooks to plain signals." },
  { id: 4, title: "4. Vercel Output v3", detail: "Emits config.json, static/ with hydration markers, and .func handlers." },
];

export default function AboutPage() {
  return (
    <section>
      <div className="hero">
        <span className="badge">Architecture</span>
        <h1>How ncc Compiles This App</h1>
        <p>Every stage runs natively in Go without shipping React or a Virtual DOM to the browser.</p>
      </div>
      <div className="kpi-grid">
        {stages.map((s) => (
          <div key={s.id} className="kpi-card">
            <p className="kpi-label">{s.title}</p>
            <p className="muted">{s.detail}</p>
          </div>
        ))}
      </div>
    </section>
  );
}
