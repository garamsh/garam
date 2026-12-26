import { useId } from "react";

import { useT } from "./env";
import type { SeatRight } from "./model";

// A policy of the organization's is written by hand, so it confirms
// nothing.
const givable = (right: SeatRight) => right.givable && right.kind !== "policy";

// What goes to the bot with a seat, as an administrator confirms it:
// the list as it is or less. What they may not give is shown and stays
// off.
export function RightsList({
  rights,
  left,
  toggle,
}: {
  rights: SeatRight[];
  // What was taken off.
  left: ReadonlySet<string>;
  toggle: (id: string) => void;
}) {
  const t = useT();
  const heading = useId();
  return (
    <div className="flex flex-col gap-1.5">
      <h3 id={heading} className="text-sm font-medium">
        {t("seat.rights")}
      </h3>
      {rights.length === 0 ? (
        <p className="text-xs text-muted-foreground">{t("seat.rights.none")}</p>
      ) : (
        <ul
          aria-labelledby={heading}
          className="max-h-60 divide-y overflow-y-auto rounded-xl border bg-card"
        >
          {rights.map((right) => (
            <li key={right.id}>
              <label className="flex min-h-10 items-center gap-3 px-3 py-2 text-sm has-disabled:text-muted-foreground">
                <input
                  type="checkbox"
                  className="size-4 shrink-0 accent-primary"
                  checked={givable(right) && !left.has(right.id)}
                  disabled={!givable(right)}
                  onChange={() => toggle(right.id)}
                />
                <span className="min-w-0 flex-1 wrap-anywhere">
                  {right.name ?? t("seat.rights.unread")}
                  {right.role && ` (${right.role})`}
                </span>
                <span className="shrink-0 text-xs text-muted-foreground">
                  {t(
                    right.kind === "policy"
                      ? "seat.rights.byHand"
                      : `seat.rights.${right.kind}`,
                  )}
                </span>
              </label>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

// The entries that are confirmed: those the caller may give and left
// on.
export const confirmed = (rights: SeatRight[], left: ReadonlySet<string>) =>
  rights
    .filter((one) => givable(one) && !left.has(one.id))
    .map((one) => one.id);
