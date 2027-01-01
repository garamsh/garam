import {
  CoworkUnsentService,
  ErrandService,
  PlaceService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";

// What the app still asks of the core beside the tasks themselves, which
// workTasks.ts reads and writes: the errands of the person's bots, and
// what is kept unsent.

export interface TaskCalls {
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
  reply: (space: string, key: string) => Promise<string>;
  keepReply: (space: string, key: string, text: string) => Promise<void>;
  dropReply: (space: string, key: string) => Promise<void>;
  // The tasks made from each message of an organization's chats.
  cards: (space: string) => Promise<Record<string, string[]>>;
  keepCard: (space: string, message: string, page: string) => Promise<void>;
  // Forgets what was kept unsent of the account's organizations.
  forgetUnsent: () => Promise<void>;
}

// Each call is the binding's own promise, or one chained on it: a call
// that waited too long is then cancelled in the core too.
export const taskCalls: TaskCalls = {
  errandBots: () => ErrandService.ErrandBots().then((bots) => bots ?? []),
  errandPassage: (space, page, bot, question) =>
    ErrandService.ErrandPassage(space, page, bot, question).then(
      (kept) => kept?.text,
    ),
  answerErrand: (errand, question, draft) =>
    ErrandService.AnswerErrand(errand, question, draft),
  restartErrand: (errand, run) => ErrandService.RestartErrand(errand, run),
  errandStopped: (errand, run) => ErrandService.ErrandStopped(errand, run),
  startBot: (name) => PlaceService.Start(name).then(() => {}),
  reply: (space, key) => CoworkUnsentService.Reply(space, key),
  keepReply: (space, key, text) =>
    CoworkUnsentService.KeepReply(space, key, text),
  dropReply: (space, key) => CoworkUnsentService.DropReply(space, key),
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

