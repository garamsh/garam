import type { ReactNode, Ref } from "react";

import type { Party, Question, Task, TaskMoveKind } from "../cowork/port/model";
import type { Refusal } from "../cowork/port/port";
import { QuestionCard } from "../cowork/task/question";
import { TaskReply } from "../cowork/task/task-window";
import { InboxTaskPane, type PaneAction } from "./task-pane";
import type { Word } from "./words";

// The moves the head offers, where the task offers them to the person.
const MOVES = ["finish", "reopen"] as const satisfies readonly TaskMoveKind[];

type Translate = (key: Word, values?: Record<string, string>) => string;

// What the foot of the pane holds. The comment box, or the place where
// the box of a question's answer is drawn: `answers` names the question,
// and is absent where what takes the place is the app's own.
export type TaskFoot =
  | { comment: { label?: string; holds?: (words: boolean) => void } }
  | { answers?: string; label: (asker: Party) => string };

// A task read beside the list, as the person reads it: the moves at its
// head, how it begins, the questions it asks and the box at its foot.
// The app reads all of it, does each move and chooses which box stands at
// the foot, so that one does not move from under its writer. It draws
// this within a CoworkProvider, which the cards and the boxes read.
export function InboxTaskReading({
  t,
  task,
  questions,
  changed,
  avatar,
  name,
  organization,
  lead,
  open,
  moving,
  move,
  putOff,
  beginning,
  headingRef,
  after,
  problem,
  foot,
  footPlace,
  setFootPlace,
}: {
  t: Translate;
  task: Task;
  // The questions to show.
  questions: readonly Question[];
  // Called as a question is answered or withdrawn.
  changed: () => void;
  avatar: ReactNode;
  name: string;
  organization?: string;
  lead?: ReactNode;
  // The way to the task's page, where the app has one.
  open?: PaneAction;
  // Whether a move is on its way.
  moving: boolean;
  move: (to: (typeof MOVES)[number]) => void;
  // Puts the task off, or brings back one put off.
  putOff: () => void;
  beginning?: string;
  headingRef?: Ref<HTMLHeadingElement>;
  after?: ReactNode;
  problem?: Refusal;
  foot?: TaskFoot;
  // The element at the foot that an answer box is drawn into, as the app
  // holds it: what follows the card may draw there too.
  footPlace: HTMLDivElement | null;
  setFootPlace: (place: HTMLDivElement | null) => void;
}) {
  const actions: PaneAction[] = [
    ...(open ? [open] : []),
    ...MOVES.filter((to) => task.moves.includes(to)).map((to) => ({
      key: to,
      label: t(to === "finish" ? "tasks.finish" : "tasks.reopen"),
      disabled: moving,
      run: () => move(to),
    })),
    ...(task.later !== undefined || task.stage === "yours"
      ? [
          {
            key: "later",
            label: t(task.later !== undefined ? "tasks.resume" : "tasks.later"),
            disabled: moving,
            run: putOff,
          },
        ]
      : []),
  ];
  return (
    <InboxTaskPane
      avatar={avatar}
      name={name}
      organization={organization}
      lead={lead}
      actions={actions}
      beginning={beginning}
      stage={task.stage}
      title={task.title || t("tasks.untitled")}
      state={t(`cowork.task.stage.${task.stage}`)}
      headingRef={headingRef}
      after={after}
      problem={problem && t(`cowork.task.task.failed.${problem}`)}
      foot={
        foot &&
        ("comment" in foot ? (
          <TaskReply
            page={task.page}
            label={foot.comment.label}
            holds={foot.comment.holds}
            tall
          />
        ) : (
          <div ref={setFootPlace} />
        ))
      }
    >
      {questions.map((question) => (
        <QuestionCard
          key={question.id}
          page={task.page}
          question={question}
          changed={changed}
          hug
          answerIn={
            foot && "answers" in foot && question.id === foot.answers
              ? { place: footPlace, label: foot.label(question.by) }
              : undefined
          }
        />
      ))}
    </InboxTaskPane>
  );
}
