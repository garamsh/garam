import type { Outcome } from "@garam/design/arrivals/model";
import type {
  Sender,
  TaskDetail,
  TaskSummary,
  Unshared,
} from "@garam/design/task-pages/model";
import type { TaskPort } from "@garam/design/task-pages/port";

import type * as worktask from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/worktask";
import type { Person } from "../core/coworkCore";
import type { WorkTaskCalls } from "../core/workTasks";
import { call } from "../cowork/coworkRefusal";

// The shared task screens' port over one organization's tasks. What a
// change is made over, the task's last move and version, is kept from
// the last read of it.
export function taskPort(
  org: string,
  orgName: string,
  calls: WorkTaskCalls,
  people: () => Promise<Person[]>,
): TaskPort {
  const read = new Map<string, { over: string; version: number }>();
  const previews = new Map<string, readonly worktask.LinkPreview[]>();
  // Names and looks fall back to the ones a task carries.
  let looks = new Map<string, Person["look"]>();
  const everyone = async () => {
    const all = await call(people());
    looks = new Map(all.map((one) => [one.id, one.look]));
    return all;
  };

  const sender = ({ id, name, bot }: worktask.Person): Sender => ({
    id,
    name,
    bot,
    look: looks.get(id),
  });
  const summary = (task: worktask.Task): TaskSummary => {
    read.set(task.id, { over: task.last.id, version: task.version });
    return {
      id: task.id,
      title: task.title,
      stage: task.stage as TaskSummary["stage"],
      assignee: sender(task.assignee),
      requestedBy: sender(task.requestedBy),
      due: task.due || undefined,
      changed: task.last.at,
      moves: task.moves ?? [],
      deletes: task.deletes,
    };
  };
  // Whom the share question of a task names, by ID.
  const named = new Map<string, string>();
  const unshared = (task: worktask.Task): Unshared[] => {
    read.set(task.id, { over: task.last.id, version: task.version });
    if (task.unshared?.length) named.set(task.id, task.assignee.id);
    return (task.unshared ?? []).map((page) => ({
      link: page.link,
      title: page.title,
      to: task.assignee.name,
    }));
  };
  const outcome = (question: worktask.Question): Outcome | undefined => {
    const { answer, withdrawnAt } = question;
    if (answer)
      return {
        by: sender(answer.by),
        at: answer.at,
        takenBack: false,
        label: answer.label || undefined,
        words: answer.words || undefined,
      };
    return withdrawnAt ? { at: withdrawnAt, takenBack: true } : undefined;
  };
  const detail = (from: worktask.Detail): TaskDetail => {
    const task = from.task;
    previews.set(task.id, from.previews ?? []);
    return {
      ...summary(task),
      space: { id: org, name: task.orgName },
      text: task.text || undefined,
      unreadable: task.unreadable,
      links: task.links ?? [],
      questions: (from.questions ?? []).map((question) => ({
        id: question.id,
        text: question.text,
        buttons: (question.buttons ??
          []) as TaskDetail["questions"][number]["buttons"],
        by: sender(question.by),
        at: question.at,
        yours: question.yours,
        outcome: outcome(question),
      })),
      moreQuestions: from.moreQuestions,
      comments: (from.comments ?? []).map((comment) => ({
        id: comment.id,
        by: sender(comment.by),
        at: comment.at,
        body: comment.body,
      })),
      writes: task.writes,
      givable: task.mayErrand === "yes" && !task.errand,
    };
  };

  return {
    list: async () => {
      const [open, done] = await Promise.all([
        call(calls.list(false)),
        call(calls.list(true)),
        everyone().catch(() => []),
      ]);
      const state = [...(open.orgs ?? []), ...(done.orgs ?? [])].find(
        (one) => one.org === org && one.state !== "read",
      );
      return {
        tasks: [...(open.tasks ?? []), ...(done.tasks ?? [])]
          .filter((task) => task.org === org)
          .map(summary),
        unread:
          state || open.orgsUnread || done.orgsUnread
            ? [{ id: org, name: state?.name || orgName, why: "failed" }]
            : [],
      };
    },
    get: async (id) => detail(await call(calls.task(org, id))),
    documents: async (task) =>
      (previews.get(task.id) ?? []).map((one) => ({
        link: one.link,
        state: one.state as "read" | "hidden" | "off" | "unavailable",
        title: one.title || undefined,
      })),
    move: async (task, move, to) =>
      unshared(
        await call(
          calls.move(org, task.id, {
            move,
            to,
            over: read.get(task.id)?.over ?? "",
          }),
        ),
      ),
    remove: (task) => call(calls.remove(org, task.id)),
    answer: async (task, question, answer) => {
      await call(calls.answer(org, task.id, question, answer));
    },
    comment: (task, body) =>
      call(calls.comment(org, task.id, crypto.randomUUID(), body)),
    link: async (task, link) => {
      await call(
        calls.link(org, task.id, link, read.get(task.id)?.version ?? 0),
      );
    },
    people: async () =>
      (await everyone()).map(({ id, name, bot, look }) => ({
        id,
        name,
        bot,
        look,
      })),
    create: async (draft) =>
      unshared(
        await call(
          calls.create(org, {
            id: draft.id,
            title: draft.title,
            text: draft.text,
            assignee: draft.assignee,
            due: draft.due,
            links: [...draft.links],
            // A question needs words of its own: a new task's are its
            // title.
            ask: draft.buttons.length
              ? { text: draft.title, buttons: [...draft.buttons] }
              : undefined,
          }),
        ),
      ),
    myBots: async () =>
      ((await call(calls.errandBots())) ?? [])
        .filter((bot) => !bot.off)
        .map((bot) => ({ id: bot.grn, name: bot.name, bot: true })),
    give: async (task, bot) =>
      unshared(
        await call(
          calls.give(
            org,
            task.id,
            crypto.randomUUID(),
            bot,
            read.get(task.id)?.over ?? "",
          ),
        ),
      ),
    share: (task, link) =>
      call(calls.share(org, task, link, named.get(task) ?? "")),
  };
}
