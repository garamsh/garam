import type { ReactNode } from "react";
import { useState } from "react";

import { Face, useT } from "../env/env";
import type { Party, Task, TaskDraft } from "../port/model";
import type { Refusal } from "../port/port";
import { DraftWindow } from "./draft-window";
import { useTaskEnv } from "./env";
import { usePartyName } from "./party";
import { StageIcon } from "./stage";
import { TaskWindow } from "./task-window";

// One line of a body: the stage's icon, the title, the state and the
// person. Pressed, it opens the window `over` it, and pressed again
// closes it.
function Line({
  icon,
  title,
  state,
  who,
  open,
  setOpen,
  over,
}: {
  icon: ReactNode;
  title: string;
  state: string;
  who: Party;
  open: boolean;
  setOpen: (open: boolean) => void;
  over: (line: HTMLElement) => ReactNode;
}) {
  const { t } = useT();
  const called = usePartyName()(who);
  const [line, setLine] = useState<HTMLButtonElement | null>(null);
  return (
    <>
      <button
        ref={setLine}
        type="button"
        data-task-line
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="-mx-3 my-0.5 flex min-h-10 w-[calc(100%+1.5rem)] items-center gap-3 rounded-row px-3 text-left text-read hover:bg-foreground/6 aria-expanded:bg-foreground/6 touch:min-h-11"
      >
        {icon}
        <span className="min-w-0 flex-1 truncate">
          {title || t("untitled")}
        </span>
        <span className="w-20 shrink-0 truncate text-xs text-muted-foreground">
          {state}
        </span>
        <span className="ml-4 flex w-32 shrink-0 items-center gap-2 text-xs text-muted-foreground max-sm:w-5">
          <Face
            id={who.id}
            called={called}
            bot={who.bot}
            look={who.look}
            size={20}
          />
          <span className="truncate max-sm:sr-only">{called}</span>
        </span>
      </button>
      {open && line && over(line)}
    </>
  );
}

export function TaskLine({
  task,
  open,
  setOpen,
  changed,
}: {
  task: Task;
  open: boolean;
  setOpen: (open: boolean) => void;
  changed: (task?: Task) => void;
}) {
  const { t } = useTaskEnv();
  return (
    <Line
      icon={<StageIcon stage={task.stage} />}
      title={task.title}
      state={t(`stage.${task.stage}`)}
      who={task.assignee}
      open={open}
      setOpen={setOpen}
      over={(line) => (
        <TaskWindow
          page={task.page}
          task={task}
          opener={{ element: line }}
          close={() => setOpen(false)}
          changed={changed}
        />
      )}
    />
  );
}

// A task being written, drawn where its line will be for its writer
// alone.
export function DraftLine({
  draft,
  open,
  setOpen,
  keep,
  discard,
  send,
  sending,
  failed,
  unkept,
}: {
  draft: TaskDraft;
  open: boolean;
  setOpen: (open: boolean) => void;
  keep: (draft: TaskDraft) => void;
  discard: () => void;
  send: (draft: TaskDraft) => Promise<void>;
  sending: boolean;
  failed?: Refusal;
  unkept: boolean;
}) {
  const { t } = useTaskEnv();
  return (
    <Line
      icon={<StageIcon stage="delivered" />}
      title={draft.title}
      state={t("task.writing")}
      who={{ id: draft.assignee, name: "", bot: false }}
      open={open}
      setOpen={setOpen}
      over={(line) => (
        <DraftWindow
          draft={draft}
          opener={{ element: line }}
          keep={keep}
          discard={discard}
          send={send}
          sending={sending}
          failed={failed}
          unkept={unkept}
          close={() => setOpen(false)}
        />
      )}
    />
  );
}
