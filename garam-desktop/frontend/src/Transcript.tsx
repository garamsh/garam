import { Button } from "@garam/design/ui/button";
import { RotateCwIcon } from "lucide-react";
import type { ReactNode, Ref } from "react";

import type { MessageTasks } from "./ChatTasks";
import type { Entry } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { useFormat, useT } from "./i18n";
import { Markdown } from "./Markdown";
import type { Names } from "./names";
import type { Unanswered } from "./unanswered";

// Whether a sign-in holds this message. Nothing is said under it: the
// chat asks for the sign-in itself.
function awaitsSignIn(entry: Entry, signInWaiting?: boolean) {
  if (entry.task !== "pending" && entry.task !== "given") return false;
  return !!signInWaiting;
}

// What is said under a message the bot holds until it has a model key or
// its engine answers, by the reason its daemon gives.
const WAITS = {
  modelKeysUnlisted: "transcript.keysUnread",
  modelKeyMissing: "transcript.keyNotFound",
  modelKeyRefused: "transcript.keyNotUsable",
  noModelKey: "transcript.noKey",
  engineUnanswered: "transcript.engineUnanswered",
} as const;

function awaits(entry: Entry) {
  if (entry.task !== "pending" && entry.task !== "given") return undefined;
  return WAITS[entry.reason as keyof typeof WAITS];
}

// The messages of a chat in order: left's on the left under its face
// and name, the other one's in a bubble on the right. Each day opens
// with its date. The message marked, where there is one, stands out and
// takes markedRef.
export function Transcript({
  entries,
  left,
  names,
  marked,
  markedRef,
  tasks,
  above,
  below,
  marks,
  again,
  resent,
  signInWaiting,
}: {
  entries: Entry[];
  left: string;
  names: Names;
  marked?: string;
  markedRef?: Ref<HTMLLIElement>;
  // What is drawn of tasks for a message, where the app keeps tasks.
  tasks?: (entry: Entry) => MessageTasks;
  // What is said of the bot's work before a message and after it.
  above?: (entry: Entry) => ReactNode;
  below?: (entry: Entry) => ReactNode;
  // Which messages got no answer; where absent, those whose tasks
  // failed.
  marks?: Unanswered["marks"];
  // Sends a marked message again, where the reader wrote these.
  again?: (entry: Entry) => void;
  // The messages already sent again, whose button takes no second press.
  resent?: ReadonlySet<string>;
  // The other waits for a sign-in, so what it holds waits with it.
  signInWaiting?: boolean;
}) {
  const t = useT();
  const format = useFormat();
  const today = new Date().toDateString();
  const dayOf = (entry: Entry) => new Date(entry.sentAt).toDateString();
  return (
    <ol aria-label={t("transcript.title")} className="flex flex-col gap-4.5">
      {entries.map((entry, at) => {
        const theirs = entry.sender === left;
        const isMarked = entry.id === marked;
        const task = tasks?.(entry);
        const time = (
          <time dateTime={entry.sentAt}>
            {format.time(entry.sentAt, { hour: "numeric", minute: "2-digit" })}
          </time>
        );
        const mark = marks
          ? marks.get(entry.id)
          : entry.task === "failed"
            ? "failed"
            : undefined;
        const wait = awaits(entry);
        const held = !!wait || awaitsSignIn(entry, signInWaiting);
        // Where the login ended partway the task is not sent again,
        // which could do a thing twice.
        const lost = entry.task === "failed" && entry.reason === "signInLost";
        return (
          <li
            key={entry.id}
            ref={isMarked ? markedRef : undefined}
            aria-current={isMarked || undefined}
            className="flex flex-col gap-4.5"
          >
            {(at === 0 || dayOf(entries[at - 1]) !== dayOf(entry)) && (
              <p className="text-center text-caption text-muted-foreground">
                {dayOf(entry) === today
                  ? t("transcript.today")
                  : format.date(entry.sentAt, {
                      month: "short",
                      day: "numeric",
                    })}
              </p>
            )}
            <div
              className={theirs ? "flex gap-2.5" : "flex justify-end gap-2.5"}
            >
              {theirs && (
                <span aria-hidden className="shrink-0">
                  <HubAvatar id={left} size={32} />
                </span>
              )}
              <div
                className={`flex min-w-0 flex-col gap-1 ${theirs ? "flex-1 items-start" : "max-w-130 items-end"}`}
              >
                <span className="sr-only">
                  {t("transcript.said", { name: names(entry.sender) })}
                </span>
                {theirs && (
                  <p className="-mb-0.5 flex items-baseline gap-2">
                    <span aria-hidden className="font-name">
                      {names(entry.sender)}
                    </span>
                    <span className="text-caption text-muted-foreground">
                      {time}
                    </span>
                  </p>
                )}
                {above?.(entry)}
                <div
                  className={`text-sm ${theirs ? "w-full" : "rounded-composer rounded-br-sm bg-muted px-3 py-2"} ${isMarked ? "ring-2 ring-ring" : ""}`}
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
                {lost && (
                  <span className="text-xs text-muted-foreground">
                    {t("transcript.signInLost")}
                  </span>
                )}
                {wait && (
                  <span className="text-xs text-muted-foreground">
                    {t(wait)}
                  </span>
                )}
                {!held && !lost && mark && (
                  <span
                    className={`text-xs ${mark === "failed" ? "text-danger" : "text-muted-foreground"}`}
                  >
                    {mark === "failed"
                      ? t("transcript.failed", { name: names(entry.recipient) })
                      : mark === "lost"
                        ? t("transcript.noAnswer")
                        : t("transcript.noAnswerYet")}
                  </span>
                )}
                {/* Words alone are sent again, so none with files; nor
                  one queued, which would then be done twice. */}
                {!held &&
                  !lost &&
                  mark &&
                  mark !== "queued" &&
                  again &&
                  !entry.files?.length && (
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={resent?.has(entry.id)}
                      onClick={() => again(entry)}
                    >
                      <RotateCwIcon aria-hidden />
                      {t("transcript.sendAgain")}
                    </Button>
                  )}
                {task?.cards}
                {task?.menu}
                {!theirs && (
                  <span className="-mt-0.25 text-caption text-muted-foreground">
                    {time}
                  </span>
                )}
              </div>
            </div>
            {below?.(entry) && <div className="pl-10.5">{below(entry)}</div>}
          </li>
        );
      })}
    </ol>
  );
}
