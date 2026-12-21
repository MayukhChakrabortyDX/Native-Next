export default function BlogPostPage({ params }: { params: { slug: string } }) {
  return (
    <section>
      <div className="hero">
        <span className="badge">Dynamic Segment</span>
        <h1>Post: {params.slug}</h1>
        <p>Matched via App Router [slug] segment pattern without reloading the shell.</p>
      </div>
    </section>
  );
}
