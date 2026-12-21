"use client";
export default function ErrorView({ error }: { error: Error }) {
  return <p>Error: {error.message}</p>;
}
