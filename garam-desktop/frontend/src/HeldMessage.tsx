import { Button } from "@garam/design/ui/button";
import { ArrowRightIcon } from "lucide-react";
import { useCallback, useState } from "react";

import {
  type HeldTask,
  TaskScope,
  TaskState,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/bottool";
import { Move } from "../bindings/github.com/garamsh/garam/lib/cowork";
import type { HubCore, Sent } from "./hub";
import { useT } from "./i18n";
import { codeOf, message } from "./message";
import type { Word } from "./messages.en";
import type { Names } from "./names";
import { answeredInTime, TASK_CHANGED } from "./tasks";
import { Transcript } from "./Transcript";
import { usePolled } from "./usePolled";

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
            className="text-danger"
            disabled={busy}
            onClick={() =>
              answer("held.denyFailed", () => core.refuseMessage(held.id))
            }
          >
            {t("held.deny")}
          </Button>
          <Button variant="ghost" disabled={busy} onClick={leave}>
            {t("held.leave")}
          </Button>
        </>
      }
    >
      <Context core={core} held={held} names={names} />
    </Held>
  );
}

// The held tasks being decided, by ID: opened again meanwhile, one takes
// no second press.
const deciding = new Set<string>();

// A task a bot gives or asks another, which waits for the owner as a
// held mail does. Its words are the bot's and the page's writers', drawn
// as text alone. said is told what came of a decision, which outlives
// this where the task is dropped; done, that the list is to be read
// again.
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
  // it is not read: nobody approves a task to they know not whom.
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
  const [, decided] = useState(0);
  const busy = deciding.has(held.id);
  const to = name ?? noName;
  const unsendable = !name || left;

  const decide = (failed: Word, call: () => Promise<void>) => {
    if (deciding.has(held.id)) return;
    deciding.add(held.id);
    decided((n) => n + 1);
    said(undefined);
    // Said above the list, so it names its task.
    const say = (words: string) =>
      said(
        t("heldTask.said", {
          title: held.title || t("inbox.untitled"),
          words,
        }),
      );
    answeredInTime(call())
      .catch((error: unknown) => {
        if (error instanceof Error && "status" in error && error.status === 0)
          say(t("heldTask.noAnswer"));
        else if (codeOf(error)?.code.startsWith("held_task."))
          say(message(error, t));
        else say(t(failed, { reason: message(error, t) }));
      })
      .finally(() => {
        deciding.delete(held.id);
        decided((n) => n + 1);
        done();
        // A task may have been made.
        dispatchEvent(new Event(TASK_CHANGED));
      });
  };

  const drop = (words: Word) => (
    <Button
      variant="outline"
      className="text-danger"
      disabled={busy}
      onClick={() =>
        decide("heldTask.refuseFailed", () => core.refuseTask(held.id))
      }
    >
      {t(words)}
    </Button>
  );
  const approve = (forGood: boolean) => () =>
    decide("heldTask.approveFailed", () => core.approveTask(held.id, forGood));

  return (
    <Held
      title={t(
        held.move === Move.MoveAsk ? "heldTask.ask" : "heldTask.assign",
        { bot, to },
      )}
      subject={held.title || t("inbox.untitled")}
      body={held.body}
      from={bot}
      to={to}
      note={
        held.state === TaskState.TaskRunning
          ? t("heldTask.running")
          : held.state === TaskState.TaskUnknown
            ? t("heldTask.unknown")
            : t("heldTask.noRule")
      }
      actions={
        held.state === TaskState.TaskUnknown ? (
          drop("heldTask.delete")
        ) : held.state === TaskState.TaskHeld ? (
          <>
            <Button disabled={busy || unsendable} onClick={approve(false)}>
              {t("heldTask.approve")}
            </Button>
            <Button
              variant="outline"
              disabled={busy || unsendable}
              onClick={approve(true)}
            >
              {held.scope === TaskScope.ScopeOrganization
                ? t("heldTask.alwaysOrganization")
                : t("heldTask.alwaysRecipient", { to })}
            </Button>
            {drop("heldTask.refuse")}
            <Button variant="ghost" disabled={busy} onClick={leave}>
              {t("held.leave")}
            </Button>
          </>
        ) : undefined
      }
    >
      {unsendable && held.state === TaskState.TaskHeld && (
        <p role="status" className="text-sm text-muted-foreground">
          {t(left ? "heldTask.leftNote" : "heldTask.unnamedNote")}
        </p>
      )}
      {held.due && (
        <p className="text-sm text-muted-foreground">
          {t("heldTask.due", { due: held.due })}
        </p>
      )}
      {held.question && (
        <div className="flex flex-col gap-1 text-sm">
          <p className="break-words whitespace-pre-wrap">
            {t("heldTask.question", { text: held.question.text })}
          </p>
          {held.question.buttons?.map((button, at) => (
            <p key={at} className="break-words text-muted-foreground">
              {button.label}
              {button.note && ` — ${button.note}`}
            </p>
          ))}
        </div>
      )}
      {held.state === TaskState.TaskHeld && (
        <p className="text-xs text-muted-foreground">
          {t("heldTask.alwaysCovers")}
        </p>
      )}
    </Held>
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
      <h1 className="screen-title break-words">{title}</h1>
      {subject && <p className="font-semibold break-words">{subject}</p>}
      <p className="text-[15px] leading-relaxed break-words whitespace-pre-wrap">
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
    <span className="rounded-md bg-muted px-2 py-0.5 font-semibold">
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
