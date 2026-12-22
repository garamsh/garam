import type { Comment, Thread } from "@garam/design/cowork/port/model";
import type { CommentPort } from "@garam/design/cowork/port/port";

import { CoworkCommentService } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as document from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { answeredInTime, type TaskCalls } from "./tasks";

// The comments of a Cowork page (ADR-0379) as the core answers them,
// and the shared screens' port over one space's.

export interface CommentCalls {
  list: (
    on: document.CommentedPage,
    query: document.CommentQuery,
  ) => Promise<document.CommentList>;
  add: (
    on: document.CommentedPage,
    draft: document.CommentDraft,
  ) => Promise<document.Comment>;
  change: (
    on: document.CommentedPage,
    id: string,
    change: document.CommentChange,
  ) => Promise<document.Comment>;
  remove: (on: document.CommentedPage, id: string) => Promise<void>;
}

export const commentCalls: CommentCalls = {
  list: async (on, query) =>
    await CoworkCommentService.CoworkComments(on, query),
  add: async (on, draft) =>
    await CoworkCommentService.AddCoworkComment(on, draft),
  change: async (on, id, change) =>
    await CoworkCommentService.ChangeCoworkComment(on, id, change),
  remove: async (on, id) =>
    await CoworkCommentService.DeleteCoworkComment(on, id),
};

// What is typed and not sent is kept where the task screens keep theirs.
export type ReplyCalls = Pick<TaskCalls, "reply" | "keepReply" | "dropReply">;

const ms = (at: unknown) => Date.parse(at as string);

const commentModel = (c: document.Comment, thread = c.id): Comment => ({
  id: c.id,
  thread: c.thread || thread,
  by: { id: c.author, name: c.name, bot: c.bot },
  body: c.body,
  at: ms(c.at),
  ...(c.editedAt && { editedAt: ms(c.editedAt) }),
  ...(c.deleted && { deleted: true }),
  ...(c.resolved && {
    resolved: { by: c.resolved.by, at: ms(c.resolved.at) },
  }),
  ...(c.unreached?.length && { unreached: c.unreached }),
});

const threadModel = (t: document.CommentThread): Thread => ({
  id: t.id,
  first: commentModel(t.first, t.id),
  count: t.count,
  lastAt: ms(t.lastAt),
  ...(t.place && {
    place: {
      quote: t.place.quote,
      ...(t.place.start != null && { start: t.place.start }),
      ...(t.place.end != null && { end: t.place.end }),
    },
  }),
  ...(t.unshared && { unshared: true }),
});

const codeOf = (error: unknown) => (error as { code?: string }).code;

export function commentPort(
  calls: CommentCalls,
  replies: ReplyCalls,
  space: string,
  open: (page: string, comment: string) => void,
): CommentPort {
  // The core asks which side holds a conversation of the person's own
  // page: this PC alone, or the page's shared copy. Each list says it.
  const unshared = new Map<string, boolean>();
  const on = (page: string, id?: string): document.CommentedPage => {
    const side = id === undefined ? undefined : unshared.get(id);
    return { space, page, ...(side !== undefined && { unshared: side }) };
  };

  const list = async (
    of: document.CommentedPage,
    query: document.CommentQuery,
  ) => {
    const read = await answeredInTime(calls.list(of, query));
    const threads = (read.threads ?? []).map(threadModel);
    const comments = (read.comments ?? []).map((c) => commentModel(c));
    if (space === "") {
      const local = new Set(threads.filter((t) => t.unshared).map((t) => t.id));
      for (const t of threads) unshared.set(t.id, local.has(t.id));
      for (const c of comments) unshared.set(c.id, local.has(c.thread));
    }
    return {
      threads,
      comments,
      version: read.version,
      revision: read.revision,
      ...(read.nextPageToken && { next: read.nextPageToken }),
    };
  };

  // A conversation no list has named, as one a notice leads to, is asked
  // of this PC and then of the copy. The core refuses the side that does
  // not hold it and sends nothing anywhere.
  const thread = async (page: string, id: string, after?: string) => {
    const query = { thread: id, ...(after && { after }) };
    if (space !== "" || unshared.has(id)) return list(on(page, id), query);
    try {
      return await list({ space, page, unshared: true }, query);
    } catch (error) {
      if (codeOf(error) !== "cowork.unknown_comment") throw error;
      return list({ space, page, unshared: false }, query);
    }
  };

  const changed = async (
    page: string,
    id: string,
    change: document.CommentChange,
  ) =>
    commentModel(await answeredInTime(calls.change(on(page, id), id, change)));

  return {
    listComments: (page, { thread: id, resolved, after } = {}) =>
      id
        ? thread(page, id, after)
        : list(on(page), {
            ...(resolved && { resolved }),
            ...(after && { after }),
          }),
    addComment: async (page, draft) => {
      const of = on(page, draft.thread);
      const made = commentModel(
        await answeredInTime(calls.add(of, draft)),
        draft.thread,
      );
      if (of.unshared != null) unshared.set(made.id, of.unshared);
      return made;
    },
    changeComment: (page, id, body) => changed(page, id, { body }),
    deleteComment: (page, id) => answeredInTime(calls.remove(on(page, id), id)),
    resolveThread: (page, id, resolved) => changed(page, id, { resolved }),
    openComment: open,
    readReply: (key) => answeredInTime(replies.reply(space, key)),
    keepReply: (key, text) =>
      answeredInTime(replies.keepReply(space, key, text)),
    dropReply: (key) => answeredInTime(replies.dropReply(space, key)),
  };
}
