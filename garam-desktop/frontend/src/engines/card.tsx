import type { ReactNode } from "react";

// The card the row of an engine to fetch stands in.
export const engineCard = (row: ReactNode) => (
  <div className="rounded-2xl border bg-card">{row}</div>
);
