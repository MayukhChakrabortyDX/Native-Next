export default function DocsCatchAll({ params }: { params: { path: string } }) {
  return (
    <article>
      <h1>Docs: {params.path}</h1>
      <p>Catch-all segment rendered natively.</p>
    </article>
  );
}
