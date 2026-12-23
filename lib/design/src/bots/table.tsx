import { type ReactNode, useEffect, useRef, useState } from "react";

import { Button } from "../ui/button";
import { useEnv } from "./env";

// One bot as the Bots screen lists it.
export type Row = {
  id: string;
  name: string;
  avatar: ReactNode;
  // What the app marks the name with, a star.
  mark?: ReactNode;
  // What else is said of the bot beside its name.
  note?: string;
  // How it is: the dot, and the word after it.
  dot: ReactNode;
  word: string;
  // The company and model it runs on, in words; the column is drawn
  // where a row names one.
  ai?: string;
  place?: ReactNode;
  pickable?: boolean;
};

export type Group = { label?: string; rows: Row[] };

// The bots picked among those that may be. A bot no longer listed is no
// longer picked, so one deleted and made again under its name comes
// back unpicked.
export function usePicked(pickable: string[]) {
  const [picked, setPicked] = useState<ReadonlySet<string>>(new Set());
  const listed = pickable.join("\n");
  const [seen, setSeen] = useState(listed);
  if (seen !== listed) {
    setSeen(listed);
    const ids = new Set(listed.split("\n"));
    setPicked(new Set([...picked].filter((id) => ids.has(id))));
  }
  return [picked, setPicked] as const;
}

// A row's bot: what opens its profile, or its name alone.
function Name({
  row,
  chosen,
  choose,
}: {
  row: Row;
  chosen?: string;
  choose?: (id: string) => void;
}) {
  const style =
    "inline-flex items-center gap-2.5 rounded-md py-1 text-left align-middle font-medium sm:mr-2 sm:pr-2";
  const inside = (
    <>
      {row.avatar}
      <span
        title={row.name}
        className="line-clamp-2 min-w-24 wrap-anywhere sm:max-w-72"
      >
        {row.name}
      </span>
      {row.mark}
    </>
  );
  if (!choose) return <span className={style}>{inside}</span>;
  return (
    <button
      type="button"
      onClick={() => choose(row.id)}
      aria-current={row.id === chosen || undefined}
      className={`${style} hover:underline`}
    >
      {inside}
    </button>
  );
}

// Every bot at once, how each is and where it runs (ADR-0365). Rows are
// picked together where the app has something to do with several.
export function BotsTable({
  groups,
  chosen,
  choose,
  selection,
  status,
}: {
  groups: Group[];
  // The row whose profile is open.
  chosen?: string;
  // Opens a row's profile; absent where a row holds all there is.
  choose?: (id: string) => void;
  selection?: {
    picked: ReadonlySet<string>;
    pick: (next: ReadonlySet<string>) => void;
    // What can be done with the picked, drawn over the list.
    actions: ReactNode;
  };
  // What is said between the actions and the list.
  status?: ReactNode;
}) {
  const { t } = useEnv();
  const rows = groups.flatMap((group) => group.rows);
  const pickable = rows.filter((row) => row.pickable);
  const count = pickable.filter((row) => selection?.picked.has(row.id)).length;
  const all = pickable.length > 0 && count === pickable.length;
  const columns = [
    "bots.name",
    "bots.state",
    ...(rows.some((row) => row.ai !== undefined) ? ["bots.ai" as const] : []),
    "bots.where",
  ] as const;
  const withAI = columns.length === 4;
  // Some picked and not all: the box over the list says so.
  const pickAll = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (pickAll.current) pickAll.current.indeterminate = count > 0 && !all;
  });
  const pick = (id: string, on: boolean) => {
    const next = new Set(selection!.picked);
    if (on) next.add(id);
    else next.delete(id);
    selection!.pick(next);
  };
  return (
    <>
      {selection && count > 0 && (
        <div
          role="toolbar"
          aria-label={t("bots.picked", { count })}
          className="flex h-11 max-w-5xl items-center gap-2 rounded-xl border bg-muted pr-2 pl-4"
        >
          <span className="mr-1.5 text-sm font-semibold">
            {t("bots.picked", { count })}
          </span>
          {selection.actions}
          <span className="flex-1" />
          <Button
            size="sm"
            variant="ghost"
            onClick={() => selection.pick(new Set())}
          >
            {t("bots.clear")}
          </Button>
        </div>
      )}
      {status}
      <table className="w-full max-w-5xl border-collapse text-sm">
        <thead>
          <tr className="h-9 border-b text-left text-[13px] text-muted-foreground">
            {selection && (
              <th className="w-10 px-3 font-medium">
                {pickable.length > 0 && (
                  <input
                    ref={pickAll}
                    type="checkbox"
                    aria-label={t("bots.pickAll")}
                    checked={all}
                    onChange={(event) =>
                      selection.pick(
                        new Set(
                          event.target.checked
                            ? pickable.map((row) => row.id)
                            : [],
                        ),
                      )
                    }
                    className="size-4 accent-primary"
                  />
                )}
              </th>
            )}
            {columns.map((column) => (
              <th
                key={column}
                // A narrow screen leaves the AI to the profile, so that
                // the name is read first.
                className={`px-2 font-medium sm:px-3 ${column === "bots.name" ? "max-sm:w-full" : ""} ${column === "bots.ai" ? "max-sm:hidden" : ""}`}
              >
                {t(column)}
              </th>
            ))}
          </tr>
        </thead>
        {groups.map((group) => (
          <tbody key={group.label ?? ""}>
            {group.label && (
              <tr className="border-b">
                <th
                  colSpan={columns.length + (selection ? 1 : 0)}
                  scope="colgroup"
                  className="px-3 pt-4 pb-1 text-left text-caption font-medium text-muted-foreground"
                >
                  {group.label}
                </th>
              </tr>
            )}
            {group.rows.map((row) => (
              <tr
                key={row.id}
                className={`h-13 border-b ${row.id === chosen ? "bg-muted/50" : ""}`}
              >
                {selection && (
                  <td className="px-2 sm:px-3">
                    {row.pickable && (
                      <input
                        type="checkbox"
                        aria-label={t("bots.pick", { name: row.name })}
                        checked={selection.picked.has(row.id)}
                        onChange={(event) => pick(row.id, event.target.checked)}
                        className="size-4 accent-primary"
                      />
                    )}
                  </td>
                )}
                <td className="px-2 sm:px-3">
                  <Name row={row} chosen={chosen} choose={choose} />
                  {row.note && (
                    <span className="inline-flex h-5 shrink-0 items-center rounded-full bg-muted px-2 align-middle text-xs font-medium text-muted-foreground">
                      {row.note}
                    </span>
                  )}
                </td>
                <td className="px-2 sm:px-3">
                  <span className="flex items-center gap-1.5 whitespace-nowrap">
                    {row.dot}
                    {row.word}
                  </span>
                </td>
                {withAI && (
                  <td className="px-2 text-muted-foreground max-sm:hidden sm:px-3">
                    {row.ai}
                  </td>
                )}
                <td className="px-2 sm:px-3">
                  <div className="flex max-w-20 sm:max-w-56">{row.place}</div>
                </td>
              </tr>
            ))}
          </tbody>
        ))}
      </table>
    </>
  );
}
