import { Face } from "@garam/design/arrivals/face";
import { Rows } from "@garam/design/components/rows-loading";
import { Marked } from "@garam/design/chat/card/marked";
import { written } from "@garam/design/lib/hidden-marks";
import { Button } from "@garam/design/ui/button";
import {
  type ReactNode,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";

import type {
  Email,
  EmailAnswer,
  EmailFile,
  EmailSend,
} from "../core/botEmail";
import { administers } from "../core/organization";
import type { Core } from "../core/place";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { usePolled } from "../lib/usePolled";
import type { Word } from "../messages.en";
import { EmailAsk } from "./EmailAsk";
import { EmailDelete } from "./EmailDelete";
import { Address, Attachments, Fact, Words } from "./EmailParts";

export type EmailCore = Pick<
  Core,
  | "emailThread"
  | "answerEmailSend"
  | "saveEmailAttachment"
  | "emailIsNoSpam"
  | "deleteEmailThread"
  | "writeToReturned"
  | "organizationRole"
>;

// Where a thread of a bot's email is: what its link names.
export interface ThreadAt {
  org: string;
  bot: string;
  thread: string;
}

const THREAD = /^grn:([^/]+)\/iam\/bot\/([^#/]+)\/email-thread\/([^#/]+)/;

/** The thread a link names, where it names one. */
export function threadOf(link: string): ThreadAt | undefined {
  const at = THREAD.exec(link);
  return at ? { org: at[1]!, bot: at[2]!, thread: at[3]! } : undefined;
}

// How often a thread that is open is read again.
const EVERY = 5_000;

// Where a send stands that takes no press. garam may name more states
// than this build knows.
const STATES: Record<string, Word> = {
  delayed: "email.state.delayed",
  sending: "email.state.sending",
  sent: "email.state.sent",
  refused: "email.state.refused",
  lapsed: "email.state.lapsed",
  failed: "email.state.failed",
  ended: "email.state.ended",
};

/**
 * One thread of a bot's email (ADR-0482), in the order it came and went:
 * text alone, with nothing in it drawn as a page or fetched, and what
 * waits for a press as it will go.
 */
export function EmailThread({
  core,
  at: { org, bot, thread },
  when,
  answered,
}: {
  core: EmailCore;
  at: ThreadAt;
  when: (at: string) => string;
  // Told once something was pressed, to read the lists again.
  answered: () => void;
}) {
  const t = useT();
  const read = useCallback(
    () => core.emailThread(org, bot, thread),
    [core, org, bot, thread],
  );
  const { data, failure, refresh } = usePolled(read, EVERY);
  const end = useRef<HTMLDivElement>(null);
  const shown = data !== undefined;
  // A long thread is opened at its end.
  useEffect(() => {
    if (shown) end.current?.scrollIntoView?.({ block: "end" });
  }, [shown]);
  const answer = (send: string) => async (pressed: EmailAnswer) => {
    try {
      await core.answerEmailSend(org, bot, send, pressed);
      answered();
    } finally {
      refresh();
    }
  };
  const save = (file: EmailFile) => core.saveEmailAttachment(org, bot, file);

  const act = async (done: Promise<void>) => {
    await done;
    refresh();
    answered();
  };

  if (!data)
    return failure ? (
      <p role="alert" className="text-sm text-destructive">
        {t("email.readFailed", { reason: failure })}
      </p>
    ) : (
      <Rows label={t("arrivals.loading")} rows={3} />
    );
  if (!data.known) return null;
  if (data.gone)
    return <p className="text-sm text-muted-foreground">{t("email.gone")}</p>;
  // What came from the spam folder is taken out of it, and no more.
  const spam = data.emails.length > 0 && data.emails.every((one) => one.spam);
  // One that went is there as the email it became.
  const went = new Map(data.sends.map((one) => [one.id, one]));
  const became = new Set(data.emails.map((one) => one.send));
  const items = [
    ...data.emails.map((email) => ({ at: email.at, email, send: undefined })),
    ...data.sends
      .filter((one) => !became.has(one.id))
      .map((send) => ({ at: send.at, email: undefined, send })),
  ].sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-start gap-3">
        <h2 className="min-w-0 flex-1 text-xl leading-7.5 font-title wrap-anywhere">
          <bdi>
            <Marked text={data.subject || t("email.noSubject")} lines={false} />
          </bdi>
        </h2>
        {!spam && data.emails.length + data.sends.length > 0 && (
          <EmailDelete
            title={t("email.deleteThread")}
            note={t("email.deleteThreadNote")}
            run={() => act(core.deleteEmailThread(org, bot, thread))}
          />
        )}
      </div>
      {failure && (
        <p role="alert" className="text-sm text-destructive">
          {t("email.readFailed", { reason: failure })}
        </p>
      )}
      {items.map(({ email, send }) =>
        email ? (
          <Came
            key={email.id}
            email={email}
            bot={bot}
            send={went.get(email.send)}
            when={when}
            save={save}
            notSpam={() => act(core.emailIsNoSpam(org, bot, email.id))}
            returned={(of) => <Returned core={core} org={org} send={of} />}
          />
        ) : (
          <Asked
            key={send!.id}
            send={send!}
            bot={bot}
            emails={data.emails}
            when={when}
            answer={answer(send!.id)}
            save={save}
            returned={<Returned core={core} org={org} send={send!} />}
          />
        ),
      )}
      <div ref={end} />
    </div>
  );
}

// One email or send of a thread: who wrote it, what they say of
// themselves in full, and the rest.
function Entry({
  name,
  face,
  after,
  time,
  children,
}: {
  name: string;
  // The bot that wrote it, or nobody garam knows.
  face?: string;
  after?: ReactNode;
  time: string;
  children: ReactNode;
}) {
  return (
    <article
      aria-label={written(name)}
      className="grid grid-cols-[1.5rem_minmax(0,1fr)] gap-x-3 text-sm leading-6"
    >
      <Face
        sender={{ id: face ?? "", name: written(name), bot: !!face }}
        size={24}
      />
      <div className="flex min-w-0 flex-col gap-2">
        <p className="flex flex-wrap gap-x-2">
          <bdi className="font-title wrap-anywhere">{written(name)}</bdi>
          {after}
          <time className="ml-auto pl-2 text-xs leading-6 text-muted-foreground">
            {time}
          </time>
        </p>
        {children}
      </div>
    </article>
  );
}

function Came({
  email,
  bot,
  send,
  when,
  save,
  notSpam,
  returned,
}: {
  email: Email;
  bot: string;
  // What it went as, of one the bot wrote.
  send?: EmailSend;
  when: (at: string) => string;
  save: (file: EmailFile) => Promise<void>;
  notSpam: () => Promise<void>;
  // What is said of one that came back.
  returned: (send: EmailSend) => ReactNode;
}) {
  const t = useT();
  const { from, out } = email;
  const list = (word: Word, boxes: Email["to"]) =>
    boxes.length > 0 && (
      <Fact name={t(word)}>
        {boxes.map((one, at) => (
          <p key={at}>
            <Address of={one} />
          </p>
        ))}
      </Fact>
    );
  return (
    <Entry
      name={from.name || from.address}
      face={out ? bot : undefined}
      time={when(email.at)}
      after={
        !out && (
          <>
            <span className="text-xs leading-6 text-warn">
              {t("arrivals.outside")}
            </span>
            <span className="min-w-0 text-xs leading-6 text-muted-foreground">
              <Address of={from} />
            </span>
          </>
        )
      }
    >
      {!out && !email.senderKnown && !email.virus && (
        <p className="text-xs text-warn">{t("email.senderUnconfirmed")}</p>
      )}
      {(out || email.to.length > 1 || email.cc.length > 0) && (
        <dl className="flex flex-col gap-1 text-xs">
          {list("email.to", email.to)}
          {list("email.cc", email.cc)}
        </dl>
      )}
      {email.virus ? (
        <p className="text-muted-foreground">{t("email.virus")}</p>
      ) : (
        <Words text={email.text} />
      )}
      {email.truncated && (
        <p className="text-xs text-muted-foreground">{t("email.truncated")}</p>
      )}
      {email.attachments.length > 0 && !email.virus && (
        <Attachments
          files={email.attachments}
          of={{ email: email.id, send: "" }}
          save={save}
        />
      )}
      {send?.state === "returned" && returned(send)}
      {email.spam && <Try word="email.notSpam" run={notSpam} />}
    </Entry>
  );
}

// A button of one act, which says why it did not go through.
function Try({ word, run }: { word: Word; run: () => Promise<void> }) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  return (
    <>
      <Button
        size="sm"
        variant="outline"
        className="self-start touch:h-11"
        disabled={busy}
        onClick={() => {
          setBusy(true);
          setFailure(undefined);
          run()
            .catch((error: unknown) =>
              setFailure(
                t("email.answerFailed", { reason: message(error, t) }),
              ),
            )
            .finally(() => setBusy(false));
        }}
      >
        {t(word)}
      </Button>
      {failure && (
        <p role="alert" className="text-xs text-destructive">
          {failure}
        </p>
      )}
    </>
  );
}

// An email that came back. Nothing more goes to the address, until an
// administrator lets it.
function Returned({
  core,
  org,
  send,
}: {
  core: EmailCore;
  org: string;
  send: EmailSend;
}) {
  const t = useT();
  const [may, setMay] = useState(false);
  const [lifted, setLifted] = useState(false);
  useEffect(() => {
    let current = true;
    core.organizationRole(org).then(
      (role) => current && setMay(administers(role)),
      // A role that is not read is no administrator's.
      () => {},
    );
    return () => {
      current = false;
    };
  }, [core, org]);
  const from = send.to.filter((one) => one.returned);
  return (
    <>
      <p className="text-xs text-destructive">
        {from.length > 0
          ? t("email.state.returned", {
              address: from.map((one) => written(one.address)).join(", "),
            })
          : t("email.state.returnedAll")}
      </p>
      {lifted ? (
        <p role="status" className="text-xs text-muted-foreground">
          {t("email.writesAgain")}
        </p>
      ) : (
        may &&
        from.length > 0 && (
          <Try
            word="email.writeAgain"
            run={async () => {
              for (const one of from)
                await core.writeToReturned(org, one.address);
              setLifted(true);
            }}
          />
        )
      )}
    </>
  );
}

function Asked({
  send,
  bot,
  emails,
  when,
  answer,
  save,
  returned,
}: {
  send: EmailSend;
  bot: string;
  emails: readonly Email[];
  when: (at: string) => string;
  answer: (answer: EmailAnswer) => Promise<void>;
  save: (file: EmailFile) => Promise<void>;
  returned: ReactNode;
}) {
  const t = useT();
  const name = send.from.name || send.from.address;
  const reply = emails.some((one) => !one.out);
  return (
    <Entry name={name} face={bot} time={when(send.at)}>
      <p className="font-semibold">
        {t(reply ? "email.wroteReply" : "email.wrote", { name: written(name) })}
      </p>
      {send.state === "waiting" || send.state === "unclear" ? (
        <EmailAsk
          // What was picked is of what was shown.
          key={send.revision}
          send={send}
          emails={emails}
          answer={answer}
          save={save}
        />
      ) : (
        <>
          {send.deleted ? (
            <p className="text-muted-foreground">{t("email.contentDeleted")}</p>
          ) : (
            <Words text={send.text} />
          )}
          {send.state === "returned" ? (
            returned
          ) : (
            <p
              className={
                send.state === "failed"
                  ? "text-xs text-destructive"
                  : "text-xs text-muted-foreground"
              }
            >
              {t(
                send.again
                  ? "email.state.sentAgain"
                  : (STATES[send.state] ?? "email.state.other"),
              )}
            </p>
          )}
        </>
      )}
    </Entry>
  );
}
