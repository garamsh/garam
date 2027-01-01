import { useState } from "react";

import { Button } from "../ui/button";
import { called } from "./called";
import { useEnv } from "./env";
import type { Happened } from "./model";

// The moves there are words for. One a newer garam names is said as a
// change.
const SAID: Record<Happened["move"], true> = {
  assign: true,
  take: true,
  progress: true,
  wait: true,
  ask: true,
  answer: true,
  withdraw: true,
  return: true,
  finish: true,
  reopen: true,
  unassign: true,
  change: true,
};

// How many show before the earlier ones are asked for.
const LAST = 3;

// What happened to a task, the earliest first, each with what its maker
// said of it: why a task was handed back is read here.
export function History({ history }: { history: readonly Happened[] }) {
  const { t, when } = useEnv();
  const [all, setAll] = useState(false);
  const shown = all ? history : history.slice(-LAST);
  const earlier = history.length - shown.length;
  return (
    <ul className="flex flex-col gap-2 text-sm leading-6">
      {earlier > 0 && (
        <li>
          <Button
            variant="ghost"
            size="sm"
            className="-ml-2.5 text-muted-foreground"
            onClick={() => setAll(true)}
          >
            {t("taskPages.earlier", { n: String(earlier) })}
          </Button>
        </li>
      )}
      {shown.map((one) => (
        <li key={one.id}>
          <p className="flex gap-2">
            <span className="min-w-0 wrap-anywhere">
              {t(`taskPages.history.${SAID[one.move] ? one.move : "change"}`, {
                // garam made what no one did.
                name: one.by
                  ? called(t, one.by, "subject")
                  : t("taskPages.garam"),
                to: one.to ? called(t, one.to, "to") : "",
              })}
            </span>
            <time className="ml-auto shrink-0 text-xs text-muted-foreground">
              {when(one.at)}
            </time>
          </p>
          {one.note && (
            <p className="whitespace-pre-wrap text-muted-foreground wrap-anywhere">
              {one.note}
            </p>
          )}
        </li>
      ))}
    </ul>
  );
}
