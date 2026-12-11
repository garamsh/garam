import type { Entry } from "./hub";
import type { Names } from "./names";

// The messages of a chat in order: left's on the left, the other one's
// on the right.
export function Transcript({
  entries,
  left,
  names,
}: {
  entries: Entry[];
  left: string;
  names: Names;
}) {
  return (
    <ol aria-label="Conversation" className="flex flex-col gap-3">
      {entries.map((entry) => {
        const theirs = entry.sender === left;
        return (
          <li
            key={entry.id}
            className={`flex flex-col gap-1 ${theirs ? "items-start" : "items-end"}`}
          >
            <span className="sr-only">{names(entry.sender)} said</span>
            <p
              className={`max-w-[85%] rounded-xl px-3.5 py-2.5 text-sm break-words whitespace-pre-wrap ${theirs ? "border bg-card" : "bg-muted"}`}
            >
              {entry.body}
            </p>
            {entry.task === "failed" && (
              <span className="text-xs text-danger">
                {names(entry.recipient)} couldn’t answer this.
              </span>
            )}
          </li>
        );
      })}
    </ol>
  );
}
