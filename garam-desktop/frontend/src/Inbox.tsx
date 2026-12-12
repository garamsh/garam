import { Button } from "@garam/design/ui/button";
import { ArrowLeftIcon } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";

import { useFormat, useT } from "./i18n";
import { HeldMail } from "./HeldMail";
import { HubAvatar } from "./HubAvatar";
import { type HubCore, Kind, type Mail, OWNER, type Sent } from "./hub";
import { MailForm } from "./MailForm";
import { Reply } from "./MailList";
import { Markdown } from "./Markdown";
import { message } from "./message";
import { nameOf } from "./names";
import { usePolled } from "./usePolled";
import { Waiting } from "./Waiting";

// What the list holds: a mail, or a mail no rule allows.
type Row = { held: Sent } | { mail: Mail };

const key = (row: Row) => ("held" in row ? `held:${row.held.id}` : row.mail.id);

// The owner's inbox: the mail down the left, the chosen one to the right.
// On a narrow window one of the two shows at a time.
export function Inbox({ core }: { core: HubCore }) {
  const format = useFormat();
  const participants = usePolled(core.participants).data;
  const names = nameOf(participants);
  const isBot = (id: string) =>
    participants?.find((one) => one.id === id)?.kind === Kind.KindBot;
  const t = useT();
  const read = useCallback(() => core.inbox(OWNER), [core]);
  const { data: mails, failure, refresh } = usePolled(read);
  const held = usePolled(core.heldMessages);
  const [selected, setSelected] = useState<string>();
  const [markFailure, setMarkFailure] = useState<string>();

  const rows: Row[] = [
    ...(held.data ?? []).map((one) => ({ held: one })),
    ...[...(mails ?? [])].reverse().map((mail) => ({ mail })),
  ];
  const chosen = rows.find((row) => key(row) === selected);

  // Focus follows the opened mail where one pane shows at a time: into the
  // mail as it opens, back to its row as it closes.
  const pane = useRef<HTMLElement>(null);
  const list = useRef<HTMLUListElement>(null);
  const closed = useRef<string | undefined>(undefined);
  useEffect(() => {
    if (selected) {
      if (!window.matchMedia?.("(min-width: 768px)").matches) {
        pane.current?.focus();
      }
      return;
    }
    if (!closed.current) return;
    const rows = list.current?.querySelectorAll<HTMLElement>("[data-key]");
    [...(rows ?? [])]
      .find((one) => one.dataset.key === closed.current)
      ?.focus();
    closed.current = undefined;
  }, [selected]);
  const close = () => {
    closed.current = selected;
    setSelected(undefined);
  };

  const open = (row: Row) => {
    setSelected(key(row));
    setMarkFailure(undefined);
    if ("held" in row || row.mail.read) return;
    core
      .markRead(row.mail.id)
      .then(refresh, (error) =>
        setMarkFailure(t("inbox.markFailed", { reason: message(error) })),
      );
  };

  const readFailure = failure ?? held.failure;
  const empty = mails && held.data && rows.length === 0;
  return (
    <div className="flex flex-col gap-4">
      <h1 className="pt-2 text-2xl font-bold tracking-tight">
        {t("inbox.title")}
      </h1>
      <Waiting core={core} names={names} />
      {readFailure && (
        <p role="alert" className="text-xs text-danger">
          {t("inbox.readFailed", { reason: readFailure })}
        </p>
      )}
      {markFailure && (
        <p role="alert" className="text-xs text-danger">
          {markFailure}
        </p>
      )}
      {empty && (
        <p className="text-sm text-muted-foreground">{t("inbox.none")}</p>
      )}
      {rows.length > 0 && (
        <div className="flex items-start gap-6">
          <ul
            ref={list}
            aria-label={t("inbox.mail")}
            className={`w-full flex-col gap-0.5 md:flex md:w-72 md:shrink-0 ${chosen ? "hidden" : "flex"}`}
          >
            {rows.map((row) => {
              const sender = "held" in row ? row.held.sender : row.mail.sender;
              const sent = "held" in row ? row.held.sentAt : row.mail.sentAt;
              const body = "held" in row ? row.held.body : row.mail.body;
              const unread = "mail" in row && !row.mail.read;
              return (
                <li key={key(row)}>
                  <button
                    type="button"
                    data-key={key(row)}
                    onClick={() => open(row)}
                    aria-current={key(row) === selected || undefined}
                    className={`flex w-full items-center gap-3 rounded-lg px-2 py-2 text-left hover:bg-muted/50 ${key(row) === selected ? "bg-muted" : ""}`}
                  >
                    <Sender
                      id={sender}
                      bot={isBot(sender)}
                      name={names(sender)}
                    />
                    <span className="block min-w-0 flex-1">
                      <span className="flex items-baseline gap-2 text-sm">
                        <span
                          className={`min-w-0 truncate ${unread ? "font-semibold" : ""}`}
                        >
                          {names(sender)}
                        </span>
                        {unread && (
                          <span className="text-xs font-semibold text-primary">
                            {t("mail.unread")}
                          </span>
                        )}
                        {"held" in row && (
                          <span className="text-xs font-semibold text-danger">
                            {t("inbox.held")}
                          </span>
                        )}
                        <time
                          dateTime={sent}
                          className="ml-auto shrink-0 text-xs text-muted-foreground"
                        >
                          {format.date(sent)}
                        </time>
                      </span>
                      <span className="block truncate text-xs text-muted-foreground">
                        {body}
                      </span>
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
          <section
            ref={pane}
            tabIndex={-1}
            aria-label={t("inbox.opened")}
            className={`min-w-0 flex-1 flex-col gap-3 md:flex ${chosen ? "flex" : "hidden"}`}
          >
            <Button
              variant="ghost"
              size="sm"
              className="self-start md:hidden"
              aria-label={t("inbox.backToList")}
              onClick={close}
            >
              <ArrowLeftIcon aria-hidden /> {t("inbox.mail")}
            </Button>
            {chosen && "held" in chosen && (
              <HeldMail
                key={chosen.held.id}
                core={core}
                held={chosen.held}
                names={names}
                done={() => {
                  close();
                  held.refresh();
                }}
                leave={close}
              />
            )}
            {chosen && "mail" in chosen && (
              <div className="flex flex-col items-start gap-3">
                <p className="flex items-center gap-2 text-sm">
                  <strong>{names(chosen.mail.sender)}</strong>
                  <time
                    dateTime={chosen.mail.sentAt}
                    className="text-xs text-muted-foreground"
                  >
                    {format.dateTime(chosen.mail.sentAt)}
                  </time>
                </p>
                <div className="text-sm">
                  <Markdown text={chosen.mail.body} />
                </div>
                <Reply key={chosen.mail.id}>
                  <MailForm
                    label={t("inbox.replyTo", {
                      name: names(chosen.mail.sender),
                    })}
                    send={(body) =>
                      core.sendMail(chosen.mail.sender, body, chosen.mail.id)
                    }
                  />
                </Reply>
              </div>
            )}
          </section>
        </div>
      )}
    </div>
  );
}

// A bot's avatar, or a person's initial.
function Sender({ id, bot, name }: { id: string; bot: boolean; name: string }) {
  if (bot) return <HubAvatar id={id} size={28} />;
  return (
    <span
      aria-hidden
      className="flex size-7 shrink-0 items-center justify-center rounded-full bg-muted text-xs font-semibold text-muted-foreground"
    >
      {name.slice(0, 1).toUpperCase()}
    </span>
  );
}
