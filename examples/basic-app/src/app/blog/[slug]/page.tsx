export default function BlogPostPage({ params }: { params: { slug: string } }) {
  return (
    <article>
      <h1>Post: {params.slug}</h1>
      <p>Rendered via dynamic App Router segment matching.</p>
    </article>
  );
}
