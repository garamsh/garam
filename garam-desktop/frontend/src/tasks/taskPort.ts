import type { Outcome } from "@garam/design/arrivals/model";
import type {
  Happened,
  Sender,
  TaskDetail,
  TaskRead,
  TaskSummary,
  Unshared,
} from "@garam/design/task-pages/model";
import type { PageTaskPort } from "@garam/design/page-tasks/port";
import type { TaskPort } from "@garam/design/task-pages/port";

import type * as worktask from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/worktask";
import type { Person } from "../core/coworkCore";
import type { WorkTaskCalls } from "../core/workTasks";
import { TASK_CHANGED } from "../core/tasks";
import { call } from "../cowork/coworkRefusal";

// How a task's status reads to one who is not in it (ADR-0521).
const STAGE_OF: Record<string, TaskSummary["stage"]> = {
  planned: "delivered",
  doing: "doing",
  waiting: "waiting",
  review: "waiting",
  done: "done",
};

// How often the tasks are read again.
const EVERY = 15_000;

// The shared task screens' port over one organization's tasks and the
// person's own beside them (ADR-0475), or over their own alone where
// `org` is empty. What is of their own goes to this PC's records alone:
// no call that names an organization carries it. What a change is made
// over, the task's last move and version, is kept from the last read of
// it.
export function taskPort(
  org: string,
  orgName: string,
  calls: WorkTaskCalls,
  people: () => Promise<Person[]>,
  ownPeople: () => Promise<Person[]>,
  // What the person's own tasks are called where they are not read.
  ownName: string,
  // The organization's pages, for a screen that says where each task
  // came from.
  pages?: () => Promise<readonly { id: string; name: string }[]>,
): TaskPort &
  PageTaskPort & {
    // A task as it was last read, for what this app alone draws of it.
    errandTask(id: string): worktask.Task | undefined;
  } {
  // Each task's side: the organization's slug, or empty for their own.
  const spaces = new Map<string, string>();
  let listing: Promise<unknown> | undefined;
  const spaceOf = async (id: string) => {
    if (!org) return "";
    // A page opened before the list is read waits for it.
    if (!spaces.has(id)) await (listing ??= list()).catch(() => {});
    return spaces.get(id) ?? org;
  };
  const read = new Map<string, { over: string; version: number }>();
  const previews = new Map<string, readonly worktask.LinkPreview[]>();
  const opened = new Map<string, worktask.Task>();
  // Names and looks fall back to the ones a task carries.
  const looks = new Map<string, Person["look"]>();
  // The person, as each side names them.
  let here: Person | undefined;
  let there: Person | undefined;
  const readPeople = async (of: () => Promise<Person[]>) => {
    const all = await call(of());
    for (const one of all) if (one.look) looks.set(one.id, one.look);
    return all;
  };
  const everyone = async () => {
    const all = org ? await readPeople(people) : [];
    there = all.find((one) => one.you);
    return all;
  };
  const mine = async () => {
    const all = await readPeople(ownPeople);
    here = all.find((one) => one.you);
    return all;
  };

  const sender = ({ id, name, bot }: worktask.Person): Sender => {
    // One person is one in the filters, whichever side the task is of.
    const said = id === here?.id && there ? there : { id, name };
    return { id: said.id, name: said.name, bot, look: looks.get(id) };
  };
  // Whether the person is the one named, on whichever side.
  const isMe = (id?: string) => !!id && (id === here?.id || id === there?.id);
  // The titles of the organization's pages, as last listed.
  let titles = new Map<string, string>();
  // The page a task was made in, or from, else the chat it was given in.
  // A page the person is not listed has no name to say.
  const sourceOf = (task: worktask.Task): TaskSummary["source"] => {
    const page =
      task.madeIn || /^(?:page|comment)\/([^/]+)/.exec(task.origin ?? "")?.[1];
    const title = page && titles.get(page);
    if (title) return { kind: "page", title };
    return task.origin?.startsWith("chat/") ? { kind: "chat" } : undefined;
  };
  const holder = (one: worktask.Person) => ({
    ...sender(one),
    you: isMe(one.id),
  });
  const summary = (task: worktask.Task): TaskSummary => {
    read.set(task.id, { over: task.last.id, version: task.version });
    spaces.set(task.id, task.org);
    return {
      id: task.id,
      personal: !task.org,
      title: task.title,
      stage: task.stage as TaskSummary["stage"],
      assignee: holder(task.assignee),
      helpers: task.helpers?.map(holder),
      source: sourceOf(task),
      requestedBy: sender(task.requestedBy),
      due: task.due || undefined,
      changed: task.last.at,
      moves: task.moves ?? [],
      deletes: task.deletes,
      start: task.start
        ? {
            state: task.start.state,
            reason: task.start.reason,
            since: task.start.since ?? undefined,
            until: task.start.until ?? undefined,
          }
        : undefined,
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
  // What taking an open question of theirs back would do.
  const withdrawal = (task: worktask.Task, question: worktask.Question) => {
    if (question.answer || question.withdrawnAt || !isMe(question.by.id))
      return undefined;
    const resumes = isMe(task.assignee.id);
    const answerer = resumes ? (task.next ?? task.requestedBy) : task.assignee;
    return { answerer: sender(answerer), resumes };
  };
  const detail = (from: worktask.Detail): TaskDetail => {
    const task = from.task;
    previews.set(task.id, from.previews ?? []);
    opened.set(task.id, task);
    return {
      ...summary(task),
      space: { id: task.org, name: task.orgName },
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
        // A task of their own has no organization to be outside of.
        outside: !!task.org && question.outside !== false,
        outcome: outcome(question),
        withdrawal: withdrawal(task, question),
      })),
      moreQuestions: from.moreQuestions,
      comments: (from.comments ?? []).map((comment) => ({
        id: comment.id,
        by: sender(comment.by),
        at: comment.at,
        body: comment.body,
        mine: isMe(comment.by.id),
        deletable: isMe(comment.by.id) || isMe(task.requestedBy.id),
      })),
      moreComments: from.moreComments,
      history: (from.moves ?? []).map((one) => ({
        id: one.id,
        move: one.move as Happened["move"],
        by: one.by ? sender(one.by) : undefined,
        to: one.to ? sender(one.to) : undefined,
        at: one.at,
        note: one.note || undefined,
      })),
      moreHistory: from.moreMoves,
      edits: task.writes && !task.unreadable,
      unlinks: task.writes,
      version: task.version,
      // A task of their own takes no organization's page, and their
      // bots are handed it by the assignee's menu.
      redates: task.writes,
      writes: task.writes && !!task.org,
      givable: !!task.org && task.mayErrand === "yes" && !task.errand,
      // Only the assignee takes a task back from their bot.
      takesBack: !!task.org && !!task.errand && task.mine,
    };
  };

  const list = async () => {
    const [open, done] = await Promise.all([
      call(calls.list(false)),
      call(calls.list(true)),
      // Read first, so the person is named as one on both sides.
      everyone().catch(() => []),
      mine().catch(() => []),
      pages?.().then(
        (all) =>
          (titles = new Map(all.map((one) => [one.id, one.name] as const))),
        () => {},
      ),
    ]);
    const both = [open, done];
    const unread: TaskRead["unread"][number][] = [];
    const state = both
      .flatMap((one) => one.orgs ?? [])
      .find((one) => one.org === org && one.state !== "read");
    if (org && (state || both.some((one) => one.orgsUnread)))
      unread.push({
        id: org,
        name: state?.name || orgName,
        why: state?.state === "moving" ? "moving" : "failed",
        retryAfter: state?.retryAfter,
      });
    if (both.some((one) => one.locked || one.pcUnread || one.unopened))
      unread.push({ id: "personal", name: ownName, why: "failed" });
    return {
      tasks: both
        .flatMap((one) => one.tasks ?? [])
        .filter((task) => !task.org || task.org === org)
        .map(summary),
      unread,
      more: both.some((one) => one.more),
    };
  };

  // A page's tasks, and those a body names, read as the list reads them.
  // Looks are read once beside them.
  let seen: Promise<unknown> | undefined;
  const some = async (reading: Promise<worktask.Task[] | null>) => {
    const [got] = await Promise.all([
      call(reading),
      (seen ??= (org ? everyone() : mine()).catch(() => [])),
    ]);
    return (got ?? []).map(summary);
  };

  return {
    ofPage: (page) => some(calls.ofPage(org, page)),
    byIds: (ids) => some(calls.byIds(org, [...ids])),
    // A person's own pages keep no lines.
    lines: org
      ? async (page) => {
          const [got] = await Promise.all([
            call(calls.pageLines(org, page)),
            (seen ??= everyone().catch(() => [])),
          ]);
          return (got ?? []).map((line) => ({
            id: line.id,
            title: line.title,
            stage: STAGE_OF[line.status] ?? "waiting",
            assignee: holder(line.assignee),
            helpers: line.helpers?.map(holder),
            due: line.due || undefined,
          }));
        }
      : undefined,
    beside: org ? orgName : undefined,
    // Nothing tells this app of another's change, so it is read again.
    // What is changed in this app is told at once.
    subscribe: (changed) => {
      const every = setInterval(changed, EVERY);
      addEventListener(TASK_CHANGED, changed);
      return () => {
        clearInterval(every);
        removeEventListener(TASK_CHANGED, changed);
      };
    },
    list: () => {
      const reading = list();
      listing = reading;
      return reading;
    },
    get: async (id) => {
      // The list reads who the person is, which says what is theirs.
      await (listing ??= list()).catch(() => {});
      const space = await spaceOf(id);
      return detail(await call(calls.task(space, id)));
    },
    documents: async (task) =>
      (previews.get(task.id) ?? []).map((one) => ({
        link: one.link,
        state: one.state as "read" | "hidden" | "off" | "unavailable",
        title: one.title || undefined,
      })),
    move: async (task, move, to, note) =>
      unshared(
        await call(
          calls.move(await spaceOf(task.id), task.id, {
            move,
            to,
            note,
            over: read.get(task.id)?.over ?? "",
          }),
        ),
      ),
    setDue: async (task, day) => {
      const space = await spaceOf(task.id);
      await call(
        calls.setDue(space, task.id, day, read.get(task.id)?.version ?? 0),
      );
    },
    remove: async (task) => call(calls.remove(await spaceOf(task.id), task.id)),
    answer: async (task, question, answer) => {
      const space = await spaceOf(task.id);
      await call(calls.answer(space, task.id, question, answer));
    },
    comment: async (task, body) => {
      const space = await spaceOf(task.id);
      await call(calls.comment(space, task.id, crypto.randomUUID(), body));
    },
    change: async (task, { title, text }) => {
      const space = await spaceOf(task.id);
      await call(
        calls.change(
          space,
          task.id,
          title ?? null,
          text ?? null,
          task.version ?? 0,
        ),
      );
    },
    withdraw: async (task, question) => {
      await call(calls.withdraw(await spaceOf(task.id), task.id, question));
    },
    editComment: async (task, comment, body) =>
      call(calls.editComment(await spaceOf(task.id), task.id, comment, body)),
    deleteComment: async (task, comment) =>
      call(calls.deleteComment(await spaceOf(task.id), task.id, comment)),
    unlink: async (task, link) => {
      await call(
        calls.unlink(await spaceOf(task.id), task.id, link, task.version ?? 0),
      );
    },
    link: async (task, link) => {
      await call(
        calls.link(org, task.id, link, read.get(task.id)?.version ?? 0),
      );
    },
    people: async (personal) =>
      (await (personal || !org ? mine() : everyone())).map(
        ({ id, name, bot, look, you }) => ({
          id,
          name,
          bot,
          look,
          you,
        }),
      ),
    create: async (draft) => {
      const space = draft.personal ? "" : org;
      spaces.set(draft.id, space);
      return unshared(
        await call(
          calls.create(space, {
            id: draft.id,
            title: draft.title,
            text: draft.text,
            assignee: draft.assignee,
            due: draft.due,
            links: [...draft.links],
            madeIn: draft.madeIn,
            helpers: draft.helpers && [...draft.helpers],
            // A question needs words of its own: a new task's are its
            // title.
            ask: draft.buttons.length
              ? { text: draft.title, buttons: [...draft.buttons] }
              : undefined,
          }),
        ),
      );
    },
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
    takeBack: async (task) =>
      call(calls.takeBack(await spaceOf(task.id), task.id)),
    errandTask: (id) => opened.get(id),
    share: (task, link) =>
      call(calls.share(org, task, link, named.get(task) ?? "")),
  };
}
