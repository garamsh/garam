import { useCallback, useEffect, useRef, useState } from "react";

import { GrantAsk, grantAsk } from "./GrantAsk";
import { HeldMail } from "./HeldMail";
import { HubAvatar } from "./HubAvatar";
import { sentWhen } from "./ChatList";
import {
  type GrantRequest,
  type HubCore,
  Kind,
  type Mail,
  OWNER,
  type Sent,
} from "./hub";
import { useFormat, useT } from "./i18n";
import { InColumn } from "./ListColumn";
import { MailForm } from "./MailForm";
import { Reply } from "./MailList";
import { Markdown } from "./Markdown";
import { message } from "./message";
import { nameOf } from "./names";
import { usePolled } from "./usePolled";
import {
  NO_ORGANIZATIONS,
  OrganizationChips,
  tagNames,
  useTags,
  type OrganizationNames,
} from "./organizationTags";

// What the list holds: a request for a grant, a mail no rule allows, or
// a mail.
type Row = { grant: GrantRequest } | { held: Sent } | { mail: Mail };

const key = (row: Row) =>
  "grant" in row
    ? `grant:${row.grant.id}`
    : "held" in row
      ? `held:${row.held.id}`
      : row.mail.id;

// Whether the owner has to answer the row.
const needsYou = (row: Row) => !("mail" in row);

type Filter = "all" | "needs" | "mail";
const FILTERS: [Filter, "inbox.all" | "inbox.needs" | "inbox.mail"][] = [
  ["all", "inbox.all"],
  ["needs", "inbox.needs"],
  ["mail", "inbox.mail"],
];

// The inbox: a mailbox chosen, the mail and what waits for the owner in
// the column, and the one chosen in the screen. Another bot's mailbox is
// only read: whether its mail is read is the bot's.
export function Inbox({
  core,
  organizations = NO_ORGANIZATIONS,
}: {
  core: HubCore;
  // The organizations this PC joined, for the organization of a mail.
  organizations?: OrganizationNames;
}) {
  const format = useFormat();
  const t = useT();
  const participants = usePolled(core.participants).data;
  const names = nameOf(participants);
  const bots = participants?.filter((one) => one.kind === Kind.KindBot) ?? [];
  const isBot = (id: string) => bots.some((one) => one.id === id);
  // Whose mailbox is shown: the owner's, or a bot's.
  const [box, setBox] = useState<string>(OWNER);
  const mine = box === OWNER;
  const read = useCallback(() => core.inbox(box), [core, box]);
  const { data: mails, failure, refresh } = usePolled(read);
  const held = usePolled(core.heldMessages);
  const grants = usePolled(core.grantRequests);
  const connectors = usePolled(core.connectors).data;
  const tags = useTags(core.mailOrganizations);
  const connectorName = (id: string) =>
    connectors?.find((one) => one.id === id)?.name ?? id;
  const [selected, setSelected] = useState<string>();
  const [filter, setFilter] = useState<Filter>("all");
  const [markFailure, setMarkFailure] = useState<string>();

  const rows: Row[] = [
    ...(mine ? (grants.data ?? []).map((one) => ({ grant: one })) : []),
    ...(mine ? (held.data ?? []).map((one) => ({ held: one })) : []),
    ...[...(mails ?? [])].reverse().map((mail) => ({ mail })),
  ].filter((row) => filter === "all" || (filter === "needs") === needsYou(row));
  const chosen = rows.find((row) => key(row) === selected);

  // Focus follows the mail opened, into the screen's section.
  const pane = useRef<HTMLElement>(null);
  const opened = useRef(false);
  useEffect(() => {
    if (opened.current) pane.current?.focus();
  }, [selected]);

  const open = (row: Row) => {
    opened.current = true;
    setSelected(key(row));
    setMarkFailure(undefined);
    if (!mine || !("mail" in row) || row.mail.read) return;
    core
      .markRead(row.mail.id)
      .then(refresh, (error) =>
        setMarkFailure(t("inbox.markFailed", { reason: message(error) })),
      );
  };

  const readFailure =
    failure ?? (mine ? (held.failure ?? grants.failure) : undefined);
  const empty =
    mails && (!mine || (held.data && grants.data)) && rows.length === 0;
  return (
    <>
      <InColumn>
        <div className="flex flex-col gap-2">
          <select
            aria-label={t("inbox.box")}
            value={box}
            onChange={(event) => {
              setBox(event.target.value);
              // "Needs you" is the owner's alone.
              setFilter("all");
              setSelected(undefined);
              opened.current = false;
            }}
            className="h-9 w-full rounded-lg border bg-background px-2 text-sm"
          >
            <option value={OWNER}>{t("inbox.mine")}</option>
            {bots.map((bot) => (
              <option key={bot.id} value={bot.id}>
                {t("inbox.botsMail", { name: bot.name })}
              </option>
            ))}
          </select>
          <div
            role="group"
            aria-label={t("inbox.filter")}
            className="flex gap-1.5"
          >
            {FILTERS.filter(([id]) => mine || id !== "needs").map(
              ([id, word]) => (
                <button
                  key={id}
                  type="button"
                  aria-pressed={filter === id}
                  onClick={() => setFilter(id)}
                  className="h-8 rounded-full border px-3 text-sm aria-pressed:border-primary aria-pressed:bg-primary/10 aria-pressed:text-primary"
                >
                  {t(word)}
                </button>
              ),
            )}
          </div>
          {readFailure && (
            <p role="alert" className="text-xs text-danger">
              {t("inbox.readFailed", { reason: readFailure })}
            </p>
          )}
          {empty && (
            <p className="px-1 text-sm text-muted-foreground">
              {t("inbox.none")}
            </p>
          )}
          <ul aria-label={t("inbox.list")} className="flex flex-col">
            {rows.map((row) => {
              const sender =
                "grant" in row
                  ? row.grant.principal
                  : "held" in row
                    ? row.held.sender
                    : row.mail.sender;
              const sent =
                "grant" in row
                  ? row.grant.askedAt
                  : "held" in row
                    ? row.held.sentAt
                    : row.mail.sentAt;
              const line =
                "grant" in row
                  ? grantAsk(row.grant, names, connectorName, t)
                  : "held" in row
                    ? t("held.wants", {
                        sender: names(row.held.sender),
                        recipient: names(row.held.recipient),
                      })
                    : row.mail.body;
              const unread = "mail" in row && mine && !row.mail.read;
              return (
                <li key={key(row)}>
                  <button
                    type="button"
                    onClick={() => open(row)}
                    aria-current={
                      (chosen && key(chosen) === key(row)) || undefined
                    }
                    className="flex w-full items-start gap-3 rounded-lg px-2 py-2.5 text-left hover:bg-muted/60 aria-[current]:bg-muted"
                  >
                    <Sender
                      id={sender}
                      bot={isBot(sender)}
                      name={names(sender)}
                    />
                    <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                      <span className="flex items-baseline gap-2">
                        <span
                          className={`min-w-0 truncate text-sm ${unread ? "font-bold" : "font-semibold"}`}
                        >
                          {names(sender)}
                        </span>
                        <time
                          dateTime={sent}
                          className="ml-auto shrink-0 text-xs text-muted-foreground"
                        >
                          {sentWhen(sent, new Date(), format)}
                        </time>
                      </span>
                      <span className="truncate text-xs text-muted-foreground">
                        {line}
                      </span>
                      {"mail" in row && (
                        <OrganizationChips
                          names={tagNames(tags, row.mail.id, organizations)}
                        />
                      )}
                      {(needsYou(row) || unread) && (
                        <span className="w-fit rounded-full bg-warn/15 px-2 text-xs font-semibold text-warn">
                          {needsYou(row) ? t("inbox.needs") : t("mail.unread")}
                        </span>
                      )}
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
        </div>
      </InColumn>
      <section
        ref={pane}
        tabIndex={-1}
        aria-label={t("inbox.opened")}
        className="min-h-0 flex-1 overflow-y-auto px-7 py-7 outline-none"
      >
        <div className="flex max-w-3xl flex-col gap-3">
          {markFailure && (
            <p role="alert" className="text-xs text-danger">
              {markFailure}
            </p>
          )}
          {chosen && "grant" in chosen && (
            <GrantAsk
              key={chosen.grant.id}
              core={core}
              request={chosen.grant}
              title={grantAsk(chosen.grant, names, connectorName, t)}
              done={grants.refresh}
            />
          )}
          {chosen && "held" in chosen && (
            <HeldMail
              key={chosen.held.id}
              core={core}
              held={chosen.held}
              names={names}
              done={held.refresh}
              leave={() => setSelected(undefined)}
            />
          )}
          {chosen && "mail" in chosen && (
            <div className="flex flex-col items-start gap-3">
              <h1 className="text-2xl font-bold tracking-tight break-words">
                {names(chosen.mail.sender)}
              </h1>
              <time
                dateTime={chosen.mail.sentAt}
                className="text-xs text-muted-foreground"
              >
                {format.dateTime(chosen.mail.sentAt)}
              </time>
              <OrganizationChips
                names={tagNames(tags, chosen.mail.id, organizations)}
              />
              <div className="text-[15px] leading-relaxed">
                <Markdown text={chosen.mail.body} />
              </div>
              {mine && (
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
              )}
            </div>
          )}
        </div>
      </section>
    </>
  );
}

// A bot's avatar, or a person's initial.
function Sender({ id, bot, name }: { id: string; bot: boolean; name: string }) {
  if (bot) return <HubAvatar id={id} size={32} />;
  return (
    <span
      aria-hidden
      className="flex size-8 shrink-0 items-center justify-center rounded-full bg-muted text-xs font-semibold text-muted-foreground"
    >
      {name.slice(0, 1).toUpperCase()}
    </span>
  );
}
