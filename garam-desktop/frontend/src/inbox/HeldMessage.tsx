import { Button } from "@garam/design/ui/button";
import { ArrowRightIcon } from "lucide-react";
import { useCallback, useState } from "react";

import {
  type HeldTask,
  TaskScope,
  TaskState,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/bottool";
import { Move } from "../../bindings/github.com/garamsh/garam/lib/cowork";
import type { HubCore, Sent } from "../core/hub";
import { Kind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import { useT } from "../i18n";
import { codeOf, message } from "../lib/message";
import type { Word } from "../messages.en";
import type { Names } from "../lib/names";
import { answeredInTime, TASK_CHANGED } from "../core/tasks";
import { Transcript } from "../chat/Transcript";
import { usePolled } from "../lib/usePolled";

// A button's words go onto a second line where the pane is too narrow
// for one.
const WRAPS = "h-auto min-h-8 shrink py-1 whitespace-normal wrap-anywhere";

// A message no permission rule allows, and what the owner can do about it.
// done is told when the message is no longer waiting here.
export function HeldMessage({
  core,
  held,
  names,
  done,
  leave,
}: {
  core: HubCore;
  held: Sent;
  names: Names;
  done: () => void;
  leave: () => void;
}) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();

  const answer = (what: Word, call: () => Promise<void>) => {
    setBusy(true);
    setFailure(undefined);
    call().then(
      () => {
        setBusy(false);
        done();
      },
      (error) => {
        setBusy(false);
        setFailure(t(what, { reason: message(error) }));
      },
    );
  };

  return (
    <Held
      title={t("held.wants", {
        sender: names(held.sender),
        recipient: names(held.recipient),
      })}
      body={held.body}
      from={names(held.sender)}
      to={names(held.recipient)}
      note={t("held.noRule")}
      failure={failure}
      actions={
        <>
          <Button
            className={WRAPS}
            disabled={busy}
            onClick={() =>
              answer("held.allowFailed", () =>
                core.approveMessage(held.id, false),
              )
            }
          >
            {t("held.allowOnce")}
          </Button>
          <Button
            variant="outline"
            className={WRAPS}
            disabled={busy}
            onClick={() =>
              answer("held.allowFailed", () =>
                core.approveMessage(held.id, true),
              )
            }
          >
            {t("held.allowAlways")}
          </Button>
          <Button
            variant="outline"
            className={`${WRAPS} text-danger`}
            disabled={busy}
            onClick={() =>
              answer("held.denyFailed", () => core.refuseMessage(held.id))
            }
          >
            {t("held.deny")}
          </Button>
          <Button
            variant="ghost"
            className={WRAPS}
            disabled={busy}
            onClick={leave}
          >
            {t("held.leave")}
          </Button>
        </>
      }
    >
      {held.kind === Kind.KindMail && (
        <p className="text-xs text-muted-foreground">
          {t("held.alwaysCovers")}
        </p>
      )}
      <Context core={core} held={held} names={names} />
    </Held>
  );
}

// The held tasks and comments being decided, by ID: opened again
// meanwhile, one takes no second press.
const deciding = new Set<string>();

// A held task or comment and how the owner decides it, its words drawn
// as text alone. said is told what came of a decision, which outlives
// this where the held thing is dropped; done, to read the list again.
export function HeldRequest({
  id,
  state,
  title,
  subject,
  body,
  from,
  to,
  unsendable,
  alwaysLabel,
  unknownNote,
  covers,
  failed,
  approve: make,
  refuse,
  said,
  done,
  leave,
  children,
}: {
  id: string;
  state: TaskState;
  title: string;
  subject: string;
  body: string;
  from: string;
  to: string;
  // Why it can't be approved, where it can't: nobody approves what goes
  // to they know not whom.
  unsendable?: string;
  // What approving for good is called, and what it covers.
  alwaysLabel: string;
  covers: string;
  // What an unknown one says, where it is not a task's words.
  unknownNote?: string;
  // What says that a decision failed.
  failed: { approve: Word; refuse: Word };
  approve: (forGood: boolean) => Promise<void>;
  refuse: () => Promise<void>;
  said: (words?: string) => void;
  done: () => void;
  leave: () => void;
  children?: React.ReactNode;
}) {
  const t = useT();
  const [, decided] = useState(0);
  const busy = deciding.has(id);

  const decide = (words: Word, call: () => Promise<void>) => {
    if (deciding.has(id)) return;
    deciding.add(id);
    decided((n) => n + 1);
    said(undefined);
    // Said above the list, so it names what it is about.
    const say = (what: string) =>
      said(t("heldTask.said", { title: subject, words: what }));
    answeredInTime(call())
      .catch((error: unknown) => {
        if (error instanceof Error && "status" in error && error.status === 0)
          say(t("heldTask.noAnswer"));
        else if (/^held_(task|comment)\./.test(codeOf(error)?.code ?? ""))
          say(message(error, t));
        else say(t(words, { reason: message(error, t) }));
      })
      .finally(() => {
        deciding.delete(id);
        decided((n) => n + 1);
        done();
        // A task may have been made, and one thing fewer waits.
        dispatchEvent(new Event(TASK_CHANGED));
      });
  };

  const drop = (words: Word) => (
    <Button
      variant="outline"
      className={`${WRAPS} text-danger`}
      disabled={busy}
      onClick={() => decide(failed.refuse, refuse)}
    >
      {t(words)}
    </Button>
  );
  const approve = (forGood: boolean) => () =>
    decide(failed.approve, () => make(forGood));

  return (
    <Held
      title={title}
      subject={subject}
      body={body}
      from={from}
      to={to}
      note={
        state === TaskState.TaskRunning
          ? t("heldTask.running")
          : state === TaskState.TaskUnknown
            ? (unknownNote ?? t("heldTask.unknown"))
            : t("heldTask.noRule")
      }
      actions={
        state === TaskState.TaskUnknown ? (
          drop("heldTask.delete")
        ) : state === TaskState.TaskHeld ? (
          <>
            <Button
              className={WRAPS}
              disabled={busy || !!unsendable}
              onClick={approve(false)}
            >
              {t("heldTask.approve")}
            </Button>
            <Button
              variant="outline"
              className={WRAPS}
              disabled={busy || !!unsendable}
              onClick={approve(true)}
            >
              {alwaysLabel}
            </Button>
            {drop("heldTask.refuse")}
            <Button
              variant="ghost"
              className={WRAPS}
              disabled={busy}
              onClick={leave}
            >
              {t("held.leave")}
            </Button>
          </>
        ) : undefined
      }
    >
      {unsendable && state === TaskState.TaskHeld && (
        <p role="status" className="text-sm text-muted-foreground">
          {unsendable}
        </p>
      )}
      {children}
      {state === TaskState.TaskHeld && (
        <p className="text-xs text-muted-foreground">{covers}</p>
      )}
    </Held>
  );
}

// A task a bot gives or asks another.
export function HeldTaskRequest({
  core,
  held,
  bot,
  to: name,
  noName,
  left,
  said,
  done,
  leave,
}: {
  core: HubCore;
  held: HeldTask;
  // The names of the bot and of whom it is for, the latter absent while
  // it is not read.
  bot: string;
  to?: string;
  // What stands for them without a name, and whether they have left the
  // organization, which approves nothing either.
  noName: string;
  left: boolean;
  said: (words?: string) => void;
  done: () => void;
  leave: () => void;
}) {
  const t = useT();
  const to = name ?? noName;
  return (
    <HeldRequest
      id={held.id}
      state={held.state}
      title={t(
        held.move === Move.MoveAsk ? "heldTask.ask" : "heldTask.assign",
        { bot, to },
      )}
      subject={held.title || t("inbox.untitled")}
      body={held.body}
      from={bot}
      to={to}
      unsendable={
        !name || left
          ? t(left ? "heldTask.leftNote" : "heldTask.unnamedNote")
          : undefined
      }
      alwaysLabel={
        held.scope === TaskScope.ScopeOrganization
          ? t("heldTask.alwaysOrganization")
          : t("heldTask.alwaysRecipient", { to })
      }
      covers={t("heldTask.alwaysCovers")}
      failed={{
        approve: "heldTask.approveFailed",
        refuse: "heldTask.refuseFailed",
      }}
      approve={(forGood) => core.approveTask(held.id, forGood)}
      refuse={() => core.refuseTask(held.id)}
      said={said}
      done={done}
      leave={leave}
    >
      {held.due && (
        <p className="text-sm text-muted-foreground">
          {t("heldTask.due", { due: held.due })}
        </p>
      )}
      {held.linkTitles?.map((title, at) => (
        <p key={at} className="text-sm wrap-anywhere text-muted-foreground">
          {t("heldTask.link", { title })}
        </p>
      ))}
      {held.question && (
        <div className="flex flex-col gap-1 text-sm">
          <p className="wrap-anywhere whitespace-pre-wrap">
            {t("heldTask.question", { text: held.question.text })}
          </p>
          {held.question.buttons?.map((button, at) => (
            <p key={at} className="wrap-anywhere text-muted-foreground">
              {button.label}
              {button.note && ` — ${button.note}`}
            </p>
          ))}
        </div>
      )}
    </HeldRequest>
  );
}

// What waits for the owner: what a bot wants, in whose words, and what
// can be done about it.
function Held({
  title,
  subject,
  body,
  from,
  to,
  note,
  failure,
  actions,
  children,
}: {
  title: string;
  subject?: string;
  body: string;
  from: string;
  to: string;
  note: string;
  failure?: string;
  actions?: React.ReactNode;
  children?: React.ReactNode;
}) {
  return (
    <div className="flex flex-col items-start gap-4">
      <h1 className="screen-title wrap-anywhere">{title}</h1>
      {subject && <p className="font-semibold wrap-anywhere">{subject}</p>}
      <p className="text-[15px] leading-relaxed wrap-anywhere whitespace-pre-wrap">
        {body}
      </p>
      <div className="flex w-full max-w-2xl flex-col items-start gap-3 rounded-xl border bg-card p-4">
        <p className="flex flex-wrap items-center gap-2 text-sm">
          <Chip>{from}</Chip>
          <ArrowRightIcon aria-hidden className="size-4" />
          <Chip>{to}</Chip>
        </p>
        <p className="text-sm text-muted-foreground">{note}</p>
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
      </div>
      {children}
    </div>
  );
}

function Chip({ children }: { children: React.ReactNode }) {
  return (
    <span className="min-w-0 rounded-md bg-muted px-2 py-0.5 font-semibold wrap-anywhere">
      {children}
    </span>
  );
}

// The chat a held message's sender and recipient had before it, shown
// on the owner's asking.
function Context({
  core,
  held,
  names,
}: {
  core: HubCore;
  held: Sent;
  names: Names;
}) {
  const t = useT();
  const [shown, setShown] = useState(false);
  return (
    <>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="self-start"
        aria-expanded={shown}
        onClick={() => setShown(!shown)}
      >
        {t("held.conversation")}
      </Button>
      {shown && <HeldConversation core={core} held={held} names={names} />}
    </>
  );
}

function HeldConversation({
  core,
  held,
  names,
}: {
  core: HubCore;
  held: Sent;
  names: Names;
}) {
  const t = useT();
  const read = useCallback(
    () => core.conversationBetween(held.sender, held.recipient),
    [core, held.sender, held.recipient],
  );
  const { data: entries, failure } = usePolled(read);
  if (failure) {
    return (
      <p role="alert" className="text-xs text-danger">
        {t("held.readFailed", { reason: failure })}
      </p>
    );
  }
  if (entries?.length === 0) {
    return (
      <p className="text-xs text-muted-foreground">
        {t("held.noChat", {
          sender: names(held.sender),
          recipient: names(held.recipient),
        })}
      </p>
    );
  }
  return (
    entries && (
      <Transcript entries={entries} left={held.recipient} names={names} />
    )
  );
}
