import { vi } from "vitest";

import type { CommentEnv } from "../cowork/env/env";
import type {
  Comment,
  CommentDraft,
  CommentList,
  Party,
  Role,
  Thread,
} from "../cowork/port/model";

const me: Party = { id: "me", name: "Me", bot: false };
export const minji: Party = { id: "minji", name: "Minji", bot: false };

export const makeComment = (
  id: string,
  body: string,
  over: Partial<Comment> = {},
): Comment => ({ id, thread: id, by: minji, body, at: Date.now(), ...over });

export const makeThread = (
  id: string,
  body: string,
  over: Partial<Thread> & { by?: Party } = {},
): Thread => {
  const { by = minji, ...rest } = over;
  return {
    id,
    first: makeComment(id, body, { by }),
    count: 1,
    lastAt: Date.now(),
    ...rest,
  };
};

export const refused = (status: number, code?: string) =>
  Object.assign(new Error("refused"), { status, code });

// A port of comments over what the test hands it: what is said through
// it is in its next lists, under the next revision.
export function commentEnv(
  held: {
    threads?: Thread[];
    replies?: Comment[];
    version?: () => number;
    kept?: (about: string) => string;
    // The person's role on the page of a task.
    role?: Role;
  } = {},
) {
  let threads = [...(held.threads ?? [])];
  let replies = [...(held.replies ?? [])];
  let revision = 1;
  let made = 0;
  const saved = (thread: Thread) =>
    (threads = threads.map((x) => (x.id === thread.id ? thread : x)));
  const inThread = (x: Thread) => [
    x.first,
    ...replies.filter((c) => c.thread === x.id),
  ];
  const port = {
    listComments: vi.fn(
      async (
        _page: string,
        {
          thread,
          resolved,
        }: { thread?: string; resolved?: boolean; after?: string } = {},
      ): Promise<CommentList> => {
        const shown = threads
          .filter((x) =>
            thread ? x.id === thread : !!x.first.resolved === !!resolved,
          )
          .map((x) => ({ ...x, count: inThread(x).length }));
        if (thread && !shown.length) throw refused(404);
        return {
          threads: shown,
          comments: thread
            ? shown.flatMap(inThread)
            : [...threads.map((x) => x.first), ...replies],
          version: held.version?.() ?? 1,
          revision,
        };
      },
    ),
    addComment: vi.fn(async (_page: string, draft: CommentDraft) => {
      revision++;
      const id = `made-${++made}`;
      const comment = makeComment(id, draft.body, {
        by: me,
        thread: draft.thread ?? id,
      });
      if (draft.thread) replies.push(comment);
      else
        threads.unshift({
          id,
          first: comment,
          count: 1,
          lastAt: comment.at,
          ...(draft.place && {
            place: {
              quote: draft.place.quote,
              start: draft.place.at,
              end: draft.place.at + draft.place.quote.length,
            },
          }),
        });
      return comment;
    }),
    changeComment: vi.fn(async (_page: string, id: string, body: string) => {
      revision++;
      const change = (c: Comment) =>
        c.id === id ? { ...c, body, editedAt: Date.now() } : c;
      replies = replies.map(change);
      threads = threads.map((x) => ({ ...x, first: change(x.first) }));
      return change(
        [...threads.map((x) => x.first), ...replies].find((c) => c.id === id)!,
      );
    }),
    deleteComment: vi.fn(async (_page: string, id: string) => {
      revision++;
      replies = replies.filter((c) => c.id !== id);
      threads = threads.filter((x) => x.id !== id);
    }),
    resolveThread: vi.fn(
      async (_page: string, id: string, resolved: boolean) => {
        revision++;
        const was = threads.find((x) => x.id === id)!;
        const first = {
          ...was.first,
          resolved: resolved ? { by: me, at: Date.now() } : undefined,
        };
        saved({ ...was, first });
        return first;
      },
    ),
    openComment: vi.fn(),
    roleOn: vi.fn(async (): Promise<Role | null> => held.role ?? "edit"),
    readReply: vi.fn(async (about: string) => held.kept?.(about) ?? ""),
    keepReply: vi.fn(async () => {}),
    dropReply: vi.fn(async () => {}),
  } satisfies CommentEnv["port"];
  const t: CommentEnv["t"] = (word, vars) =>
    vars ? `${word} ${Object.values(vars).join(" ")}` : word;
  return { port, t };
}
