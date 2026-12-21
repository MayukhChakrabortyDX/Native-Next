import Counter from "./components/Counter";
import TodoList from "./components/TodoList";

const features = [
  { id: 1, label: "Zero runtime signal objects" },
  { id: 2, label: "Compile-time static loop unrolling" },
  { id: 3, label: "Vercel Build Output API v3" },
];

export default function HomePage() {
  return (
    <section>
      <h1>Native Next (2027 Edition)</h1>
      <p>Compiled from Next.js 16 App Router into templates and signals.</p>
      <ul className="features">
        {features.map((f) => (
          <li key={f.id}>{f.label}</li>
        ))}
      </ul>
      <Counter step={2} />
      <TodoList />
    </section>
  );
}
