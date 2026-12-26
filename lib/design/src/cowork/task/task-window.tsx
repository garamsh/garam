import { useCallback, useEffect, useState } from "react";

import { Button } from "../../ui/button";
import { TEXTUAL } from "../blocks/kinds";
import { CommentBox } from "../comments/box";
import { Unreached } from "../comments/conversation";
import { whyNot } from "../comments/env";
import { SaidBy } from "../comments/said";
import { plain } from "../editor/blocks";
import { inlineIn } from "../editor/inline";
import { useEnv, useT } from "../env/env";
import type { Block, Comment, Question, Role, Task } from "../port/model";
import { refusalOf } from "../port/port";
import { type Opener, SmallWindow } from "../window/small-window";
import { useTaskEnv } from "./env";
import { PartyChip } from "./party";
import { QuestionCard } from "./question";
import { StageIcon } from "./stage";

// How many of the page's lines the window shows.
const BEGINNING = 6;
export const beginningOf = (blocks: Block[]) =>
  blocks
    .filter((b) => TEXTUAL.includes(b.type))
    .map((b) => plain(b.text).trim())
    .filter(Boolean)
    .slice(0, BEGINNING)
    .join("\n");

const settledAt = (q: Question) => q.answer?.at ?? q.withdrawnAt;
// The questions the window draws: the open ones, or the one settled last.
const drawnOf = (questions: Question[]) => {
  const open = questions.filter((q) => settledAt(q) === undefined);
  if (open.length) return open;
  return questions
    .toSorted((a, b) => (settledAt(a) ?? 0) - (settledAt(b) ?? 0))
    .slice(-1);
};

// A reply on a task is a comment about its page as a whole (ADR-0379
// decision 10). What is sent here is shown over the box; the rest is on
// the page. There is no box for someone who may not comment on that
// page, or while it is not known whether they may.
export function TaskReply({
  page,
  label,
  tall,
  holds,
}: {
  page: string;
  // What the box asks, where not the plain word for a reply.
  label?: string;
  tall?: boolean;
  // Told as the box begins to hold words, and as it holds none again.
  holds?: (words: boolean) => void;
}) {
  const { comments } = useEnv();
  const [sent, setSent] = useState<Comment>();
  const [role, setRole] = useState<Role | null>(null);
  const roles = comments?.port;
  useEffect(() => {
    if (!roles) return;
    let current = true;
    roles.roleOn(page).then(
      (role) => current && setRole(role),
      () => current && setRole(null),
    );
    return () => {
      current = false;
    };
  }, [roles, page]);
  if (!comments || role === null || role === "view") return null;
  const { t, port } = comments;
  return (
    <>
      {sent && (
        <SaidBy comment={sent}>
          <p className="break-words whitespace-pre-wrap">
            {plain(inlineIn(sent.body).replace(/<br>/g, "\n"))}
          </p>
          <Unreached comment={sent} />
        </SaidBy>
      )}
      <CommentBox
        about={`page/${page}`}
        store={port}
        label={label ?? t("comment.reply")}
        tall={tall}
        holds={holds}
        sendLabel={t("comment.send")}
        send={async (body) => {
          try {
            setSent(await port.addComment(page, { body }));
            return undefined;
          } catch (error) {
            return whyNot(error);
          }
        }}
      />
    </>
  );
}

// The way back to the conversation a task was made from (ADR-0379
// decision 10), for someone who may read its page.
function FromComment({ origin, close }: { origin: string; close: () => void }) {
  const { comments } = useEnv();
  const { port } = useTaskEnv();
  const [, page, comment] = /^comment\/([^/]+)\/([^/]+)$/.exec(origin) ?? [];
  const [readable, setReadable] = useState<string>();
  useEffect(() => {
    if (!page) return;
    let current = true;
    port.getPage(page).then(
      () => current && setReadable(page),
      // Not read or not to be read: the way is not offered.
      () => {},
    );
    return () => {
      current = false;
    };
  }, [port, page]);
  if (!comments || !page || !comment || readable !== page) return null;
  return (
    <Button
      variant="ghost"
      size="sm"
      onClick={() => {
        // The conversation may open on this very page.
        close();
        comments.port.openComment(page, comment);
      }}
      className="-ml-2 self-start text-muted-foreground touch:h-11"
    >
      {comments.t("comment.openOrigin")}
    </Button>
  );
}

interface Read {
  task: Task;
  beginning: string;
  questions: Question[];
}

// A task in the small window, over what its page holds: a line of a
// body, a card of a chat. What is known of it is shown at once and the
// rest as it is read.
export function TaskWindow({
  page,
  task: known,
  opener,
  close,
  changed,
}: {
  page: string;
  task?: Task;
  opener: Opener;
  close: () => void;
  // The task as it was read or left here; absent where it changed in a
  // way that has to be read again.
  changed: (task?: Task) => void;
}) {
  const { t, port } = useTaskEnv();
  const { t: say } = useT();
  const [read, setRead] = useState<Read>();
  const [failed, setFailed] = useState<"task.shut" | "task.unread">();

  const load = useCallback(async () => {
    try {
      const [task, questions, body] = await Promise.all([
        port.getTask(page),
        port.listQuestions(page),
        port.getPage(page),
      ]);
      setRead({ task, questions, beginning: beginningOf(body.blocks) });
      setFailed(undefined);
      changed(task);
    } catch (error) {
      const gone =
        refusalOf(error) === "denied" ||
        (error instanceof Error && "status" in error && error.status === 404);
      setFailed(gone ? "task.shut" : "task.unread");
    }
  }, [port, page, changed]);
  useEffect(() => {
    const first = setTimeout(() => void load());
    return () => clearTimeout(first);
  }, [load]);

  const shut = failed === "task.shut";
  const task = shut ? undefined : (read?.task ?? known);
  const drawn = drawnOf(read?.questions ?? []);
  // Whoever asks the person something, or else whose task it is.
  const who = drawn.find((q) => q.yours)?.by ?? task?.assignee;

  return (
    <SmallWindow
      label={task ? task.title || say("untitled") : t("task.shut")}
      opener={opener}
      close={close}
    >
      {task && who && (
        <>
          <div className="mb-0.5 flex items-center gap-2 text-xs leading-5 text-muted-foreground">
            <StageIcon stage={task.stage} />
            <span className="flex-1">{t(`stage.${task.stage}`)}</span>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => port.openTask(page)}
              className="-mr-2 h-5 text-xs font-normal touch:h-11"
            >
              {t("task.openPage")}
            </Button>
          </div>
          <h2 className="text-base leading-6 font-semibold break-words">
            {task.title || say("untitled")}
          </h2>
          <PartyChip who={who} size={24} />
          {read?.beginning && (
            <p className="mb-1 line-clamp-4 leading-copy break-words whitespace-pre-line text-foreground/85">
              {read.beginning}
            </p>
          )}
          {task.origin && <FromComment origin={task.origin} close={close} />}
          {drawn.map((q) => (
            <QuestionCard
              key={q.id}
              page={page}
              question={q}
              changed={() => void load()}
            />
          ))}
          {/* Another answer to a question is a move, and has its box. */}
          {read && !drawn.some((q) => q.yours) && <TaskReply page={page} />}
        </>
      )}
      {failed && (
        <div role="alert" className="flex items-center gap-2">
          <span className="flex-1 text-muted-foreground">{t(failed)}</span>
          {!shut && (
            <Button
              variant="outline"
              size="sm"
              onClick={() => void load()}
              className="touch:h-11"
            >
              {say("fault.again")}
            </Button>
          )}
        </div>
      )}
    </SmallWindow>
  );
}
