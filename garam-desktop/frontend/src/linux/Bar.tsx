// How much of a download came.
export function Bar({
  label,
  got,
  total,
}: {
  label: string;
  got: number;
  total: number;
}) {
  const part = total > 0 ? Math.round((got / total) * 100) : 0;
  return (
    <div
      role="progressbar"
      aria-label={label}
      aria-valuenow={part}
      aria-valuemin={0}
      aria-valuemax={100}
      className="h-1 w-full overflow-hidden rounded-full bg-muted"
    >
      <div className="h-full bg-primary" style={{ width: `${part}%` }} />
    </div>
  );
}
