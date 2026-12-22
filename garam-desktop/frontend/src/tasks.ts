import type {
  AnswerDraft,
  NewTask,
  Question,
  Task,
  TaskDraft,
  TaskMoveDraft,
} from "@garam/design/cowork/port/model";
import { QuestionSettled, type TaskPort } from "@garam/design/cowork/port/port";

import {
  CoworkTaskService,
  CoworkUnsentService,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as document from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";

// The tasks of both kinds of space (ADR-0377) as the core answers them,
// and the shared screens' port over one space's.

// What a task's move asks of the core: the `space` is an organization's
// id, empty for the person's own.
export interface TaskCalls {
  pageTasks: (space: string, page: string) => Promise<document.Task[]>;
  task: (space: string, page: string) => Promise<document.Task>;
  questions: (space: string, page: string) => Promise<document.TaskQuestion[]>;
  create: (space: string, draft: document.TaskDraft) => Promise<document.Task>;
  move: (
    space: string,
    page: string,
    draft: document.TaskMoveDraft,
  ) => Promise<document.Task>;
  answer: (
    space: string,
    page: string,
    question: string,
    draft: document.TaskAnswerDraft,
  ) => Promise<document.TaskAnswered>;
  withdraw: (
    space: string,
    page: string,
    question: string,
  ) => Promise<document.Task>;
  drafts: (space: string, page: string) => Promise<TaskDraft[]>;
  keepDraft: (space: string, draft: TaskDraft) => Promise<void>;
  dropDraft: (space: string, id: string) => Promise<void>;
  reply: (space: string, key: string) => Promise<string>;
  keepReply: (space: string, key: string, text: string) => Promise<void>;
  dropReply: (space: string, key: string) => Promise<void>;
  // The open tasks and the done ones that name the person, and what
  // changes tell them, of every space.
  inbox: () => Promise<InboxTasks>;
  done: () => Promise<InboxTasks>;
  // The personal tasks made from a message of a chat.
  fromChat: () => Promise<document.Task[]>;
  notices: () => Promise<InboxNotices>;
  readNotice: (org: string, id: string) => Promise<void>;
  // Forgets what was kept unsent of the account's organizations.
  forgetUnsent: () => Promise<void>;
}

export interface InboxTasks {
  tasks: document.Task[];
  counts: document.TaskCounts;
  orgsUnread: boolean;
}

export interface InboxNotices {
  notices: document.TaskNotice[];
  orgsUnread: boolean;
}

export const taskCalls: TaskCalls = {
  pageTasks: async (space, page) =>
    (await CoworkTaskService.PageTasks(space, page)) ?? [],
  task: async (space, page) => await CoworkTaskService.Task(space, page),
  questions: async (space, page) =>
    (await CoworkTaskService.Questions(space, page)) ?? [],
  create: async (space, draft) => await CoworkTaskService.Create(space, draft),
  move: async (space, page, draft) =>
    await CoworkTaskService.Move(space, page, draft),
  answer: async (space, page, question, draft) =>
    await CoworkTaskService.Answer(space, page, question, draft),
  withdraw: async (space, page, question) =>
    await CoworkTaskService.Withdraw(space, page, question),
  drafts: async (space, page) =>
    (await CoworkUnsentService.Drafts(space, page)) ?? [],
  keepDraft: async (space, draft) =>
    await CoworkUnsentService.KeepDraft(space, draft),
  dropDraft: async (space, id) =>
    await CoworkUnsentService.DropDraft(space, id),
  reply: async (space, key) => await CoworkUnsentService.Reply(space, key),
  keepReply: async (space, key, text) =>
    await CoworkUnsentService.KeepReply(space, key, text),
  dropReply: async (space, key) =>
    await CoworkUnsentService.DropReply(space, key),
  inbox: async () => {
    const list = await CoworkTaskService.Inbox();
    return { ...list, tasks: list.tasks ?? [] };
  },
  done: async () => {
    const list = await CoworkTaskService.Done();
    return { ...list, tasks: list.tasks ?? [] };
  },
  fromChat: async () => (await CoworkTaskService.FromChat()) ?? [],
  notices: async () => {
    const list = await CoworkTaskService.Notices();
    return { ...list, notices: list.notices ?? [] };
  },
  readNotice: async (org, id) => await CoworkTaskService.ReadNotice(org, id),
  forgetUnsent: async () => await CoworkUnsentService.Forget(),
};

// How long a call waits for the core before it is told as unanswered.
export const TASK_WAIT = 20_000;

// Gives an error the status and the code the screens tell a refusal by,
// which the core puts in its cause.
const refused = (error: unknown) => {
  if (error instanceof Error) {
    const cause = error.cause as
      { status?: unknown; code?: unknown } | undefined;
    if (typeof cause?.status === "number")
      Object.assign(error, { status: cause.status });
    if (typeof cause?.code === "string")
      Object.assign(error, { code: cause.code });
  }
  return error;
};

// The call's answer, or a status 0 refusal once it has waited too long.
export const answeredInTime = <T>(work: Promise<T>): Promise<T> =>
  new Promise<T>((resolve, reject) => {
    const timer = setTimeout(
      () =>
        reject(Object.assign(new Error("no answer in time"), { status: 0 })),
      TASK_WAIT,
    );
    work.then(
      (value) => {
        clearTimeout(timer);
        resolve(value);
      },
      (error: unknown) => {
        clearTimeout(timer);
        reject(refused(error));
      },
    );
  });

const ms = (at: unknown) => Date.parse(at as string);

export const questionModel = (q: document.TaskQuestion): Question => ({
  id: q.id,
  text: q.text,
  buttons: (q.buttons ?? []) as Question["buttons"],
  by: q.by,
  at: ms(q.at),
  yours: q.yours,
  ...(q.withdrawnAt && { withdrawnAt: ms(q.withdrawnAt) }),
  ...(q.answer && {
    answer: {
      by: q.answer.by,
      at: ms(q.answer.at),
      ...(q.answer.button !== undefined && q.answer.button !== null
        ? { button: q.answer.button, label: q.answer.label ?? "" }
        : { words: q.answer.words ?? "" }),
    },
  }),
});

export const taskModel = (task: document.Task): Task => ({
  org: task.org ?? "",
  orgName: task.orgName ?? "",
  page: task.page,
  title: task.title,
  status: task.status as string as Task["status"],
  stage: task.stage as string as Task["stage"],
  assignee: task.assignee,
  requestedBy: task.requestedBy,
  ...(task.accountable && { accountable: task.accountable }),
  ...(task.next && { next: task.next }),
  ...(task.due && {
    due: {
      start: task.due.start,
      ...(task.due.end && { end: task.due.end }),
    },
  }),
  ...(task.origin && { origin: task.origin }),
  last: {
    id: task.last.id,
    move: task.last.move as Task["last"]["move"],
    by: task.last.by,
    at: task.last.id ? ms(task.last.at) : 0,
    status: task.last.status as string as Task["status"],
    ...(task.last.to && { to: task.last.to }),
    ...(task.last.note && { note: task.last.note }),
    ...(task.last.question && { question: task.last.question }),
  },
  ...(task.answered && { answered: questionModel(task.answered) }),
  questions: task.questions,
  moves: (task.moves ?? []) as string[] as Task["moves"],
  ...(task.later && { later: ms(task.later) }),
  ...(task.doneAt && { doneAt: ms(task.doneAt) }),
});

const askOf = (ask: NewTask["ask"]) =>
  (ask ?? null) as document.TaskDraft["ask"];

// The shared screens' task port over one space. `open` shows a task's
// page.
export function taskPort(
  calls: TaskCalls,
  space: string,
  open: (page: string) => void,
): TaskPort {
  const task = (work: Promise<document.Task>) =>
    answeredInTime(work).then(taskModel);
  return {
    listPageTasks: async (page) =>
      (await answeredInTime(calls.pageTasks(space, page))).map(taskModel),
    getTask: (page) => task(calls.task(space, page)),
    listQuestions: async (page) =>
      (await answeredInTime(calls.questions(space, page))).map(questionModel),
    createTask: (made) =>
      task(
        calls.create(space, {
          title: made.title,
          body: made.body ?? "",
          assignee: made.assignee ?? "",
          due: made.due ?? "",
          parent: made.parent ?? "",
          origin: made.origin ?? "",
          ask: askOf(made.ask),
        }),
      ),
    moveTask: (page, draft: TaskMoveDraft) =>
      task(
        calls.move(space, page, {
          move: draft.move as string as document.TaskMoveDraft["move"],
          over: draft.over,
          to: draft.to ?? "",
          note: draft.note ?? "",
          ask: askOf(draft.ask),
        }),
      ),
    answerQuestion: async (page, question, draft: AnswerDraft) => {
      const answered = await answeredInTime(
        calls.answer(space, page, question, draft),
      );
      if (answered.settled)
        throw new QuestionSettled(questionModel(answered.settled));
      if (!answered.task) throw new Error("the answer carried no task");
      return taskModel(answered.task);
    },
    withdrawQuestion: (page, question) =>
      task(calls.withdraw(space, page, question)),
    openTask: open,
    readTaskDrafts: (page) => answeredInTime(calls.drafts(space, page)),
    keepTaskDraft: (draft) => answeredInTime(calls.keepDraft(space, draft)),
    dropTaskDraft: (id) => answeredInTime(calls.dropDraft(space, id)),
    readReply: (key) => answeredInTime(calls.reply(space, key)),
    keepReply: (key, text) => answeredInTime(calls.keepReply(space, key, text)),
    dropReply: (key) => answeredInTime(calls.dropReply(space, key)),
  };
}
