import { useContext } from "react";
import { ContentFrom } from "@garam/design/chat/content-from";
import { quoteOf } from "@garam/design/chat/quote";
import { type ChatLine, ChatTranscript } from "@garam/design/chat/transcript";
import { Button } from "@garam/design/ui/button";
import { RotateCwIcon } from "lucide-react";
import type { ReactNode, Ref } from "react";

import { accountLabel } from "../auth/accounts";
import type { MessageTasks } from "./ChatTasks";
import { failedWord } from "./failed";
import { Disclosure } from "../components/Disclosure";
import type { Entry } from "../core/hub";
import { useFormat, useT } from "../i18n";
import { Markdown, plainText } from "../components/Markdown";
import { LinkOpener } from "../lib/linkOpener";
import type { Word } from "../messages.en";
import type { Names } from "../lib/names";
import { dayClock } from "../lib/dayClock";
import { UNABLE } from "../lib/unable";
import type { Unanswered } from "./unanswered";
import { wokeWords } from "../core/wokeWords";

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
  usageLimit: "transcript.usageLimit",
  organizationUnreached: "transcript.organizationUnreached",
  organizationSignedOut: "transcript.organizationSignedOut",
} as const;

// What is said under a message that failed as its key has nothing left.
const SPENT = {
  balanceEmpty: "transcript.balanceEmpty",
  keyLimit: "transcript.keyLimit",
} as const;

// What is said under a message that an organization's bot did not begin.
const KEPT_BACK = {
  organizationRefused: "transcript.organizationRefused",
  organizationStopped: "transcript.organizationStopped",
} as const;

// Why a request from outside was not done, by the reason its message
// holds; none for a reason this app does not know.
function refused({ outside, task, reason = "" }: Entry): Word | undefined {
  if (!outside || task !== "failed") return undefined;
  if (reason === "botInOrganization") return "transcript.botInOrganization";
  if (reason === "waitedTooLong") return "transcript.waitedTooLong";
  return UNABLE[reason];
}

function awaits(entry: Entry) {
  if (entry.task !== "pending" && entry.task !== "given") return undefined;
  return WAITS[entry.reason as keyof typeof WAITS];
}

// The messages of a chat of two in order: left's on the left, the other
// one's in a bubble on the right. The message marked, where there is one, stands out and
// takes markedRef.
export function Transcript({
  entries,
  left,
  names,
  marked,
  markedRef,
  tasks,
  asks,
  above,
  below,
  marks,
  again,
  resent,
  signInWaiting,
  limitEnds,
  keyAlone,
  told,
  explained,
  all = entries,
  reply,
  download,
  changeKey,
}: {
  entries: Entry[];
  left: string;
  names: Names;
  marked?: string;
  markedRef?: Ref<HTMLLIElement>;
  // What is drawn of tasks for a message, where the app keeps tasks.
  tasks?: (entry: Entry) => MessageTasks;
  // What the bot asks with, drawn under a message.
  asks?: (entry: Entry) => ReactNode;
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
  // When the usage limit the other waits for ends, where it does.
  limitEnds?: string;
  // The other's engine runs on a model key alone, so one that waits for
  // a key may need its model chosen first.
  keyAlone?: boolean;
  // Why nothing is answered, and what to do about it, is said elsewhere.
  told?: boolean;
  // The messages that reason was said of, once it is gone.
  explained?: ReadonlySet<string>;
  // The messages a reply's quote is looked for in, where entries is only
  // a part of them.
  all?: Entry[];
  // Starts a reply that quotes a message; absent where none is written.
  reply?: (id: string) => void;
  // Downloads the file at an index of a message; absent, files are only
  // named.
  download?: (id: string, index: number) => void;
  // Opens where the other's model key is changed; absent where nowhere
  // does.
  changeKey?: () => void;
}) {
  const t = useT();
  const openLink = useContext(LinkOpener);
  const format = useFormat();
  const today = new Date().toDateString();
  const byId = new Map(all.map((entry) => [entry.id, entry]));
  // What the reader's own message quotes. An answer replies to the
  // message it answers, which is not a quote.
  const quoted = (entry: Entry): ChatLine["quote"] => {
    if (entry.sender === left) return undefined;
    const said = quoteOf(entry, (id) => byId.get(id));
    if (said === "unknown") return { text: t("transcript.quoteUnknown") };
    return said && { author: names(said.sender), text: plainText(said.body) };
  };
  const lines = entries.map((entry): ChatLine => {
    const theirs = entry.sender === left;
    const task = tasks?.(entry);
    const sent = new Date(entry.sentAt);
    const mark = marks
      ? marks.get(entry.id)
      : entry.task === "failed"
        ? "failed"
        : undefined;
    const wait = awaits(entry);
    const held = !!wait || awaitsSignIn(entry, signInWaiting);
    // Where the login ended partway the task is not sent again, which
    // could do a thing twice.
    const lost = entry.task === "failed" && entry.reason === "signInLost";
    // Sent again it would be stopped again: it still began on another
    // device, and this bot is not for those.
    const elsewhere =
      entry.task === "failed" &&
      (entry.reason === "notBegun" || entry.reason === "noSandbox");
    const spent =
      entry.task === "failed"
        ? SPENT[entry.reason as keyof typeof SPENT]
        : undefined;
    const keptBack =
      entry.task === "failed"
        ? KEPT_BACK[entry.reason as keyof typeof KEPT_BACK]
        : undefined;
    const keyRefused = entry.task === "failed" && entry.reason === "keyRefused";
    const under = below?.(entry);
    const why = refused(entry);
    const failure = failedWord(entry.failure?.reason);
    const failed = failure && (
      <span className="text-xs text-danger">{t(failure)}</span>
    );
    const unsaid = !!failure && !!entry.failure?.alone;
    // A bot's files stand with its words, over the time and the
    // actions; the reader's own stay under the bubble.
    const files = entry.files && entry.files.length > 0 && (
      <ul aria-label={t("transcript.files")} className="flex flex-wrap gap-1.5">
        {entry.files.map((file, index) => (
          <li key={`${file.name}/${index}`} className="max-w-48">
            {download ? (
              <button
                type="button"
                className="block max-w-full truncate rounded-md bg-muted px-2 py-0.5 text-xs outline-none hover:text-foreground hover:underline focus-visible:ring-3 focus-visible:ring-ring/50 max-md:min-h-11"
                onClick={() => download(entry.id, index)}
              >
                {file.name}
              </button>
            ) : (
              <span className="block truncate rounded-md bg-muted px-2 py-0.5 text-xs">
                {file.name}
              </span>
            )}
          </li>
        ))}
      </ul>
    );
    // A wake is garam's line to the bot, which the reader did not say.
    const woke = entry.woke;
    return {
      id: entry.id,
      // Nor did the reader say an automation's instruction.
      note: !!woke || !!entry.byAutomation,
      mine: !theirs,
      name: names(entry.sender),
      said: t("transcript.said", { name: names(entry.sender) }),
      sentAt: entry.sentAt,
      time: format.time(entry.sentAt, { hour: "numeric", minute: "2-digit" }),
      dayKey: sent.toDateString(),
      today: sent.toDateString() === today,
      day:
        sent.toDateString() === today
          ? t("transcript.today")
          : format.date(entry.sentAt, { month: "short", day: "numeric" }),
      body: woke ? (
        wokeWords(woke, t, format)
      ) : entry.byAutomation ? (
        <Disclosure
          label={t("transcript.byAutomation", {
            task: entry.body.trim().split("\n")[0] ?? "",
          })}
        >
          {entry.body}
        </Disclosure>
      ) : unsaid ? (
        failed
      ) : theirs && files ? (
        <div className="flex flex-col gap-2">
          <Markdown text={entry.body} />
          {files}
        </div>
      ) : entry.outside ? (
        <div className="flex flex-col gap-1">
          <Markdown text={entry.body} />
          <Disclosure
            label={t("transcript.outside")}
            note={entry.outsideCut ? t("transcript.outsideCut") : undefined}
          >
            {entry.outside}
          </Disclosure>
        </div>
      ) : entry.contentFrom ? (
        <div className="flex flex-col gap-1.5">
          <Markdown text={entry.body} />
          <ContentFrom
            sources={entry.contentFrom}
            label={t("card.from")}
            open={openLink}
          />
        </div>
      ) : (
        <Markdown text={entry.body} />
      ),
      quote: quoted(entry),
      current: entry.id === marked,
      above: above?.(entry),
      menu: woke ? undefined : task?.menu,
      under: (
        <>
          {!theirs && files}
          {lost && (
            <span className="text-xs text-muted-foreground">
              {t("transcript.signInLost")}
            </span>
          )}
          {entry.task === "failed" && entry.reason === "automationOnLogin" && (
            <span className="text-xs text-muted-foreground">
              {t("transcript.automationOnLogin")}
            </span>
          )}
          {entry.task === "failed" && entry.reason === "notBegun" && (
            <span className="text-xs text-muted-foreground">
              {t("transcript.notBegun")}
            </span>
          )}
          {entry.task === "failed" && entry.reason === "noSandbox" && (
            <span className="text-xs text-muted-foreground">
              {t("transcript.noSandbox")}
            </span>
          )}
          {wait && (
            <span className="text-xs text-muted-foreground">
              {wait === "transcript.usageLimit" && limitEnds
                ? t("transcript.usageLimitUntil", {
                    time: dayClock(limitEnds, format),
                  })
                : t(
                    wait === "transcript.noKey" && keyAlone
                      ? "transcript.noModelOrKey"
                      : wait,
                  )}
            </span>
          )}
          {entry.restarted && !held && (
            <span className="text-xs text-muted-foreground">
              {t("transcript.restarted")}
            </span>
          )}
          {entry.stoppedForMemory && !held && (
            <span className="text-xs text-muted-foreground">
              {t("transcript.stoppedForMemory")}
            </span>
          )}
          {entry.task === "failed" && entry.reason === "outOfMemory" && (
            <span className="text-xs text-danger">
              {t("transcript.outOfMemory")}
            </span>
          )}
          {entry.forgot && !held && (
            <span className="text-xs text-muted-foreground">
              {t("transcript.forgot")}
            </span>
          )}
          {entry.movedTo && !held && (
            <span className="text-xs text-muted-foreground">
              {t("transcript.movedTo", {
                account: accountLabel(entry.movedTo, t),
              })}
            </span>
          )}
          {spent && <span className="text-xs text-danger">{t(spent)}</span>}
          {keptBack && !why && (
            <span className="text-xs text-danger">{t(keptBack)}</span>
          )}
          {!unsaid && failed}
          {why && <span className="text-xs text-danger">{t(why)}</span>}
          {keyRefused && !why && (
            <>
              <span className="text-xs text-danger">
                {t("transcript.keyRefused")}
              </span>
              {changeKey && (
                <Button variant="outline" size="sm" onClick={changeKey}>
                  {t("transcript.changeKey")}
                </Button>
              )}
            </>
          )}
          {!held &&
            !why &&
            !lost &&
            !spent &&
            !keyRefused &&
            !told &&
            mark &&
            !explained?.has(entry.id) && (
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
          {/* Words alone are sent again, so none with files or a request
            from outside; nor one queued, which would then be done
            twice. */}
          {!woke &&
            !held &&
            !lost &&
            !elsewhere &&
            !told &&
            mark &&
            mark !== "queued" &&
            again &&
            !entry.files?.length &&
            !entry.outside && (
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
          {asks?.(entry)}
        </>
      ),
      below: under,
      text: woke ? undefined : unsaid ? t(failure) : entry.body,
    };
  });
  return (
    <ChatTranscript
      label={t("transcript.title")}
      lines={lines}
      copy={{
        label: t("transcript.copy"),
        write: (text) => navigator.clipboard.writeText(text),
      }}
      reply={reply && { label: t("transcript.reply"), start: reply }}
      currentRef={markedRef}
      direct
    />
  );
}
