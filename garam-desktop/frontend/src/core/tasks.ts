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
  PlaceService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type {
  TaskInbox as InboxTaskList,
  TaskNoticeInbox as NoticeList,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";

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
  // Puts the task off for the person until a time, and takes that back.
  defer: (space: string, page: string, until: string) => Promise<void>;
  resume: (space: string, page: string) => Promise<void>;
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
  // An organization's task given to one of the person's own bots, taken
  // back, and the bots it can be given to (ADR-0398).
  assignErrand: (
    space: string,
    page: string,
    draft: document.TaskErrandDraft,
  ) => Promise<document.Task>;
  releaseErrand: (space: string, page: string) => Promise<void>;
  errandBots: () => Promise<document.ErrandBot[]>;
  // The person's own words a bot of this PC asks to copy into the task,
  // which this PC alone keeps.
  errandPassage: (
    space: string,
    page: string,
    bot: string,
    question: string,
  ) => Promise<string | undefined>;
  answerErrand: (
    errand: string,
    question: string,
    draft: document.ErrandAnswerDraft,
  ) => Promise<document.Task>;
  restartErrand: (errand: string, run: number) => Promise<document.Task>;
  // The PC's word for why the run ended, empty where it knows none.
  errandStopped: (errand: string, run: number) => Promise<string>;
  startBot: (name: string) => Promise<void>;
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
  // One organization's part of the lists of the Inbox, read alone.
  ofOrg: (org: string) => Promise<OrgInbox>;
  notices: () => Promise<InboxNotices>;
  readNotice: (fromServer: boolean, id: string) => Promise<void>;
  // The pages made from each message of an organization's chats.
  cards: (space: string) => Promise<Record<string, string[]>>;
  keepCard: (space: string, message: string, page: string) => Promise<void>;
  // Forgets what was kept unsent of the account's organizations.
  forgetUnsent: () => Promise<void>;
}

export interface InboxTasks {
  tasks: document.Task[];
  counts: document.TaskCounts;
  orgsUnread: boolean;
  // How each organization went, where garam says.
  orgs?: document.OrgRead[];
}

export interface InboxNotices {
  notices: document.TaskNotice[];
  orgsUnread: boolean;
  orgs?: document.OrgRead[];
}

export interface OrgInbox {
  tasks: InboxTasks;
  done: InboxTasks;
  notices: InboxNotices;
}

const tasksOf = (list: InboxTaskList): InboxTasks => ({
  ...list,
  tasks: list.tasks ?? [],
  orgs: list.orgs ?? [],
});

const noticesOf = (list: NoticeList): InboxNotices => ({
  ...list,
  notices: list.notices ?? [],
  orgs: list.orgs ?? [],
});

// Each call is the binding's own promise, or one chained on it: a call
// that waited too long is then cancelled in the core too.
export const taskCalls: TaskCalls = {
  pageTasks: (space, page) =>
    CoworkTaskService.PageTasks(space, page).then((all) => all ?? []),
  task: (space, page) => CoworkTaskService.Task(space, page),
  questions: (space, page) =>
    CoworkTaskService.Questions(space, page).then((all) => all ?? []),
  create: (space, draft) => CoworkTaskService.Create(space, draft),
  move: (space, page, draft) => CoworkTaskService.Move(space, page, draft),
  defer: (space, page, until) => CoworkTaskService.Defer(space, page, until),
  resume: (space, page) => CoworkTaskService.Resume(space, page),
  answer: (space, page, question, draft) =>
    CoworkTaskService.Answer(space, page, question, draft),
  withdraw: (space, page, question) =>
    CoworkTaskService.Withdraw(space, page, question),
  assignErrand: (space, page, draft) =>
    CoworkTaskService.AssignErrand(space, page, draft),
  releaseErrand: (space, page) => CoworkTaskService.ReleaseErrand(space, page),
  errandBots: () => CoworkTaskService.ErrandBots().then((bots) => bots ?? []),
  errandPassage: (space, page, bot, question) =>
    CoworkTaskService.ErrandPassage(space, page, bot, question).then(
      (kept) => kept?.text,
    ),
  answerErrand: (errand, question, draft) =>
    CoworkTaskService.AnswerErrand(errand, question, draft),
  restartErrand: (errand, run) => CoworkTaskService.RestartErrand(errand, run),
  errandStopped: (errand, run) => CoworkTaskService.ErrandStopped(errand, run),
  startBot: (name) => PlaceService.Start(name).then(() => {}),
  drafts: (space, page) =>
    CoworkUnsentService.Drafts(space, page).then((all) => all ?? []),
  keepDraft: (space, draft) => CoworkUnsentService.KeepDraft(space, draft),
  dropDraft: (space, id) => CoworkUnsentService.DropDraft(space, id),
  reply: (space, key) => CoworkUnsentService.Reply(space, key),
  keepReply: (space, key, text) =>
    CoworkUnsentService.KeepReply(space, key, text),
  dropReply: (space, key) => CoworkUnsentService.DropReply(space, key),
  inbox: async () => tasksOf(await CoworkTaskService.Inbox()),
  done: async () => tasksOf(await CoworkTaskService.Done()),
  fromChat: async () => (await CoworkTaskService.FromChat()) ?? [],
  notices: async () => noticesOf(await CoworkTaskService.Notices()),
  ofOrg: async (org) => {
    const read = await CoworkTaskService.OfOrg(org);
    return {
      tasks: tasksOf(read.tasks),
      done: tasksOf(read.done),
      notices: noticesOf(read.notices),
    };
  },
  readNotice: (fromServer, id) => CoworkTaskService.ReadNotice(fromServer, id),
  cards: (space) =>
    CoworkUnsentService.Cards(space).then((all) =>
      Object.fromEntries(
        Object.entries(all ?? {}).map(([of, pages]) => [of, pages ?? []]),
      ),
    ),
  keepCard: (space, message, page) =>
    CoworkUnsentService.KeepCard(space, message, page),
  forgetUnsent: () => CoworkUnsentService.Forget(),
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

// Cancels a call of the core, where the promise is one that can be.
const cancel = (work: Promise<unknown>) => {
  if ("cancel" in work && typeof work.cancel === "function") work.cancel();
};

// The call's answer, or a status 0 refusal once it has waited too long,
// when the call is cancelled.
export const answeredInTime = <T>(
  work: Promise<T>,
  wait = TASK_WAIT,
): Promise<T> =>
  new Promise<T>((resolve, reject) => {
    const timer = setTimeout(() => {
      // Coded, so the screen says it in its own language.
      const unanswered = new Error("no answer in time", {
        cause: { code: "app.unanswered" },
      });
      reject(Object.assign(unanswered, { status: 0 }));
      cancel(work);
    }, wait);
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

// Raised on the window as a task is answered or moved, or a question
// withdrawn: what is counted of the tasks is then read again.
export const TASK_CHANGED = "garam:task-changed";

// Raised on the window as a task's window shares a page: who the page
// is shared with is then read again.
export const PAGE_SHARED = "garam:page-shared";

// Raised whatever the call answered, since one that went unanswered may
// have been done.
export const telling = <T>(work: Promise<T>): Promise<T> =>
  work.finally(() => window.dispatchEvent(new Event(TASK_CHANGED)));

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
      telling(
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
      ),
    moveTask: (page, draft: TaskMoveDraft) =>
      telling(
        task(
          calls.move(space, page, {
            move: draft.move as string as document.TaskMoveDraft["move"],
            over: draft.over,
            to: draft.to ?? "",
            note: draft.note ?? "",
            ask: askOf(draft.ask),
          }),
        ),
      ),
    answerQuestion: async (page, question, draft: AnswerDraft) => {
      const answered = await telling(
        answeredInTime(calls.answer(space, page, question, draft)),
      );
      if (answered.settled)
        throw new QuestionSettled(questionModel(answered.settled));
      if (!answered.task) throw new Error("the answer carried no task");
      return taskModel(answered.task);
    },
    withdrawQuestion: (page, question) =>
      telling(task(calls.withdraw(space, page, question))),
    openTask: open,
    readTaskDrafts: (page) => answeredInTime(calls.drafts(space, page)),
    keepTaskDraft: (draft) => answeredInTime(calls.keepDraft(space, draft)),
    dropTaskDraft: (id) => answeredInTime(calls.dropDraft(space, id)),
    readReply: (key) => answeredInTime(calls.reply(space, key)),
    keepReply: (key, text) => answeredInTime(calls.keepReply(space, key, text)),
    dropReply: (key) => answeredInTime(calls.dropReply(space, key)),
  };
}
