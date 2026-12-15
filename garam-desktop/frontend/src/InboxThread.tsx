import { Button } from "@garam/design/ui/button";
import { Textarea } from "@garam/design/ui/textarea";
import { ArrowRightIcon } from "lucide-react";
import { useState } from "react";

import { sentWhen } from "./ChatList";
import { type Mail, Standing } from "./hub";
import { useFormat, useT } from "./i18n";
import type { Word } from "./messages.en";
import { Markdown } from "./Markdown";
import { message } from "./message";
import { OrganizationChips } from "./organizationTags";

// The one a thread or a new message is with, as the Inbox shows them.
export type Counterpart = {
  id: string;
  name: string;
  // A bot of this PC: it reads its Inbox when it next works.
  bot: boolean;
  // What it is to the reader, as "Your bot · this PC".
  who: string;
};

// What the Inbox says of when a counterpart reads a message: a bot of
// this PC reads it when it next works, as no message wakes it.
export function CounterpartStatus({ bot }: { bot: boolean }) {
  const t = useT();
  if (!bot) return null;
  return (
    <span className="w-fit shrink-0 rounded-full bg-warn/15 px-2 text-xs font-semibold text-warn">
      {t("inbox.checksLater")}
    </span>
  );
}

// The words of each mark the message server puts on a message it
// carried here, of where its sender stands to the reader's
// organization. A message sent on this PC carries none.
const STANDINGS: Partial<Record<Standing, Word>> = {
  [Standing.StandingInOrg]: "inbox.inOrg",
  [Standing.StandingOutOfOrg]: "inbox.outOfOrg",
  [Standing.StandingUnknown]: "inbox.unknownSender",
};

// A message from outside the organization, or from a sender the server
// could not tell, shows folded: the reader opens it on purpose.
export const folded = (standing?: Standing) =>
  standing === Standing.StandingOutOfOrg ||
  standing === Standing.StandingUnknown;

// The mark the message server put on a message, as the desktop was
// given it: the desktop works none out (ADR-0321).
export function StandingBadge({ standing }: { standing?: Standing }) {
  const t = useT();
  const word = standing && STANDINGS[standing];
  if (!word) return null;
  const tone =
    standing === Standing.StandingInOrg
      ? "bg-muted text-muted-foreground"
      : "bg-warn/15 text-warn";
  return (
    <span
      className={`w-fit shrink-0 rounded-full px-2 text-xs font-semibold ${tone}`}
    >
      {t(word)}
    </span>
  );
}

// The messages the reader exchanged with one counterpart, oldest first,
// what the reader sent on the right. reply is absent where the reader
// only reads, as another bot's Inbox.
export function InboxThread({
  other,
  mails,
  reader,
  organizationsOf,
  reply,
  chat,
}: {
  other: Counterpart;
  mails: Mail[];
  // Whose side the thread is read from.
  reader: string;
  // The organizations of a message, by its id.
  organizationsOf: (id: string) => readonly string[];
  reply?: (body: string, repliedTo: string) => Promise<void>;
  // Opens the chat with the counterpart, where it is one of this PC's
  // bots.
  chat?: () => void;
}) {
  const t = useT();
  const format = useFormat();
  const now = new Date();
  // The latest message the reader received, which a reply answers.
  const answered = [...mails].reverse().find((one) => one.sender !== reader);
  return (
    <div className="flex h-full min-h-0 flex-col">
      <header className="flex items-center gap-3 border-b px-7 py-4">
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <h1 className="truncate text-base">
            <span className="font-semibold">{other.name}</span>
            <span className="text-muted-foreground"> · {other.who}</span>
          </h1>
          <CounterpartStatus bot={other.bot} />
        </div>
        {chat && (
          <Button variant="outline" onClick={chat}>
            {t("inbox.talkInChat")}
          </Button>
        )}
      </header>
      <ol
        aria-label={t("inbox.thread", { name: other.name })}
        className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-7 py-6"
      >
        {mails.map((mail) => {
          const mine = mail.sender === reader;
          return (
            <li
              key={mail.id}
              className={`flex max-w-[75%] flex-col gap-1 ${mine ? "items-end self-end" : "items-start self-start"}`}
            >
              <StandingBadge standing={mail.standing} />
              <div
                className={`rounded-2xl px-3.5 py-2 text-[15px] leading-relaxed break-words ${mine ? "rounded-br-sm bg-primary/10" : "rounded-bl-sm border bg-card"}`}
              >
                {folded(mail.standing) ? (
                  <details>
                    <summary className="cursor-pointer text-sm text-muted-foreground">
                      {t("inbox.showMessage")}
                    </summary>
                    <Markdown text={mail.body} />
                  </details>
                ) : (
                  <Markdown text={mail.body} />
                )}
              </div>
              <OrganizationChips names={organizationsOf(mail.id)} />
              <time
                dateTime={mail.sentAt}
                title={format.dateTime(mail.sentAt)}
                className="text-xs text-muted-foreground"
              >
                {sentWhen(mail.sentAt, now, format)}
              </time>
            </li>
          );
        })}
      </ol>
      {reply ? (
        <div className="flex flex-col gap-1.5 px-7 pb-5">
          <Compose
            key={other.id}
            label={t("inbox.replyTo", { name: other.name })}
            send={(body) => reply(body, answered?.id ?? "")}
          />
          <p className="text-xs text-muted-foreground">
            {other.bot
              ? t("inbox.botReadsLater", { name: other.name })
              : t("inbox.landsIn", { name: other.name })}
          </p>
        </div>
      ) : (
        <p className="px-7 pb-5 text-xs text-muted-foreground">
          {t("inbox.othersOwn")}
        </p>
      )}
    </div>
  );
}

// A message being written. Enter sends and Shift+Enter breaks the line;
// the draft stays until the core has taken it.
export function Compose({
  label,
  send,
  disabled = false,
}: {
  label: string;
  send: (body: string) => Promise<void>;
  disabled?: boolean;
}) {
  const t = useT();
  const [draft, setDraft] = useState("");
  const [sending, setSending] = useState(false);
  const [failure, setFailure] = useState<string>();
  const sendable = !disabled && !sending && draft.trim() !== "";
  const submit = () => {
    if (!sendable) return;
    setSending(true);
    setFailure(undefined);
    send(draft).then(
      () => {
        // What was typed meanwhile stays.
        setDraft((now) => (now === draft ? "" : now));
        setSending(false);
      },
      (error) => {
        setFailure(t("inbox.sendFailed", { reason: message(error) }));
        setSending(false);
      },
    );
  };
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
      className="flex flex-col gap-1.5"
    >
      <div className="flex items-end gap-2 rounded-xl border bg-card p-2 shadow-sm">
        <Textarea
          aria-label={label}
          placeholder={label}
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
          // An Enter that ends an input method's composition, as in
          // Korean, sends nothing.
          onKeyDown={(event) => {
            if (
              event.key !== "Enter" ||
              event.shiftKey ||
              event.nativeEvent.isComposing
            )
              return;
            event.preventDefault();
            submit();
          }}
          className="max-h-40 min-h-10 border-0 shadow-none focus-visible:ring-0"
        />
        <Button
          type="submit"
          size="icon"
          aria-label={t("inbox.send")}
          title={t("inbox.send")}
          disabled={!sendable}
        >
          <ArrowRightIcon aria-hidden />
        </Button>
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </form>
  );
}
