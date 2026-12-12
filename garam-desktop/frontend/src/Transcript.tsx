import type { Ref } from "react";

import type { Entry } from "./hub";
import { useT } from "./i18n";
import { Markdown } from "./Markdown";
import type { Names } from "./names";

// The messages of a chat in order: left's on the left, the other one's
// on the right. The message marked, where there is one, stands out and
// takes markedRef.
export function Transcript({
  entries,
  left,
  names,
  marked,
  markedRef,
}: {
  entries: Entry[];
  left: string;
  names: Names;
  marked?: string;
  markedRef?: Ref<HTMLLIElement>;
}) {
  const t = useT();
  return (
    <ol aria-label={t("transcript.title")} className="flex flex-col gap-3">
      {entries.map((entry) => {
        const theirs = entry.sender === left;
        const isMarked = entry.id === marked;
        return (
          <li
            key={entry.id}
            ref={isMarked ? markedRef : undefined}
            aria-current={isMarked || undefined}
            className={`flex flex-col gap-1 ${theirs ? "items-start" : "items-end"}`}
          >
            <span className="sr-only">
              {t("transcript.said", { name: names(entry.sender) })}
            </span>
            <div
              className={`max-w-[85%] rounded-xl px-3.5 py-2.5 text-sm ${theirs ? "border bg-card" : "bg-muted"} ${isMarked ? "ring-2 ring-ring" : ""}`}
            >
              <Markdown text={entry.body} />
            </div>
            {entry.task === "failed" && (
              <span className="text-xs text-danger">
                {t("transcript.failed", { name: names(entry.recipient) })}
              </span>
            )}
          </li>
        );
      })}
    </ol>
  );
}
