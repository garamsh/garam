import { lineDiff } from "../lib/line-diff";
import { cn } from "../lib/utils";
import { useEnv } from "./env";

// A part of what the bots are given, as bare text. Against the version
// in use each line taken out or put in is marked, in words too.
export function Bare({
  label,
  before,
  after,
  read,
}: {
  label: string;
  // Absent where nothing was applied yet.
  before?: string;
  after: string;
  // Set in the reading face, for a text read on its own screen.
  read?: boolean;
}) {
  return (
    <section aria-label={label} className="flex min-w-0 flex-col gap-1">
      <h3
        className={
          read
            ? "flex min-h-8 items-center text-name font-semibold"
            : "text-xs text-muted-foreground"
        }
      >
        {label}
      </h3>
      <div
        className={cn(
          "border bg-card whitespace-pre-wrap wrap-anywhere",
          read
            ? "mt-2 rounded-2xl px-3 py-5 text-name leading-6"
            : "rounded-xl py-3 font-mono text-xs leading-read",
        )}
      >
        {lineDiff(before ?? after, after).map(({ mark, line }, at) => (
          <div
            key={at}
            data-mark={mark}
            className={`flex min-h-5 gap-2 px-3 ${mark === "+" ? "bg-foreground/10" : mark === "-" ? "text-muted-foreground" : ""}`}
          >
            {!(read && before === undefined) && (
              <span aria-hidden className="w-2 shrink-0 select-none">
                {mark}
              </span>
            )}
            <span className="min-w-0">
              {mark !== " " && (
                <Marked mark={mark} />
              )}
              {line}
            </span>
          </div>
        ))}
      </div>
    </section>
  );
}

// Says a marked line's mark in words. Only a marked line asks for the
// skills' words, so a text shown on its own needs none.
function Marked({ mark }: { mark: string }) {
  const { t } = useEnv();
  return (
    <span className="sr-only">
      {t(mark === "+" ? "skills.apply.added" : "skills.apply.removed")}{" "}
    </span>
  );
}
