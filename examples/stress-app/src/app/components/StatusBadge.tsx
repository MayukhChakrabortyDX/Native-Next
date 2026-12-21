export default function StatusBadge({ label = "LIVE" }: { label?: string }) {
  return <span className="pill">{label}</span>;
}
