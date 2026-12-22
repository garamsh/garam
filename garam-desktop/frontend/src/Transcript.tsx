import type { Ref } from "react";

import type { MessageTasks } from "./ChatTasks";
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
  tasks,
}: {
  entries: Entry[];
  left: string;
  names: Names;
  marked?: string;
  markedRef?: Ref<HTMLLIElement>;
  // What is drawn of tasks for a message, where the app keeps tasks.
  tasks?: (entry: Entry) => MessageTasks;
}) {
  const t = useT();
  return (
    <ol aria-label={t("transcript.title")} className="flex flex-col gap-5">
      {entries.map((entry) => {
        const theirs = entry.sender === left;
        const isMarked = entry.id === marked;
        const task = tasks?.(entry);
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
              className={`text-[15px] leading-relaxed ${theirs ? "w-full" : "max-w-[80%] rounded-2xl bg-muted px-4 py-3"} ${isMarked ? "ring-2 ring-ring" : ""}`}
            >
              <Markdown text={entry.body} />
            </div>
            {entry.files && entry.files.length > 0 && (
              <ul
                aria-label={t("transcript.files")}
                className="flex flex-wrap gap-1.5"
              >
                {entry.files.map((file, index) => (
                  <li
                    key={`${file.name}/${index}`}
                    className="max-w-48 truncate rounded-md bg-muted px-2 py-0.5 text-xs"
                  >
                    {file.name}
                  </li>
                ))}
              </ul>
            )}
            {entry.task === "failed" && (
              <span className="text-xs text-danger">
                {t("transcript.failed", { name: names(entry.recipient) })}
              </span>
            )}
            {task?.cards}
            {task?.menu}
          </li>
        );
      })}
    </ol>
  );
}
