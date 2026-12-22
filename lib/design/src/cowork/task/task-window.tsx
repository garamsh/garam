import { useCallback, useEffect, useState } from "react";

import { Button } from "../../ui/button";
import { TEXTUAL } from "../blocks/kinds";
import { plain } from "../editor/blocks";
import { useT } from "../env/env";
import type { Block, Question, Task } from "../port/model";
import { refusalOf } from "../port/port";
import { type Opener, SmallWindow } from "../window/small-window";
import { useTaskEnv } from "./env";
import { PartyChip } from "./party";
import { QuestionCard } from "./question";
import { StageIcon } from "./stage";

// How many of the page's lines the window shows.
const BEGINNING = 6;
const beginningOf = (blocks: Block[]) =>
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
          <div className="flex items-center gap-2 text-muted-foreground">
            <StageIcon stage={task.stage} />
            <span className="flex-1">{t(`stage.${task.stage}`)}</span>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => port.openTask(page)}
              className="-mr-2 touch:h-11"
            >
              {t("task.openPage")}
            </Button>
          </div>
          <h2 className="text-page font-semibold break-words">
            {task.title || say("untitled")}
          </h2>
          <PartyChip who={who} size={24} />
          {read?.beginning && (
            <p className="line-clamp-4 break-words whitespace-pre-line text-foreground/85">
              {read.beginning}
            </p>
          )}
          {drawn.map((q) => (
            <QuestionCard
              key={q.id}
              page={page}
              question={q}
              changed={() => void load()}
            />
          ))}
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
