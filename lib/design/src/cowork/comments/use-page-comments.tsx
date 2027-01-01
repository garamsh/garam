import {
  type ReactNode,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import { pageTitle } from "../tree/title";
import { plain } from "../editor/blocks";
import { offsetIn } from "../editor/caret";
import { inlineIn } from "../editor/inline";
import { layOut } from "../editor/markdown";
import {
  carry,
  type Drawn,
  drawnOf,
  type Spot,
  stretchOf,
} from "../editor/places";
import { useEnv } from "../env/env";
import type {
  Block,
  Comment,
  Page,
  PlaceDraft,
  Role,
  Thread,
} from "../port/model";
import { canEdit, type Pages } from "../tree/tree";
import { type Opener, SmallWindow } from "../window/small-window";
import { CommentBox } from "./box";
import { CommentLinkProvider, type FromComment } from "./context";
import { Conversation } from "./conversation";
import { whyNot } from "./env";
import { CommentsList } from "./list";
import { boxesOf, CommentMarks, lineOf, type Marked } from "./marks";
import { type OpenThreads, useComments } from "./use-comments";
import type { CommentWord } from "./words";

// What a page's comments ask of the page as it is held: usePage answers
// both.
export interface PageDoor {
  // The page once all that is written on it is kept; null where it
  // cannot be.
  saved: () => Promise<Page | null>;
  // Reads the page again, keeping what is written on it.
  reread: () => Promise<void>;
  // A comment to open the page at, as a notice names it. Another object
  // opens it again.
  openAt?: { comment: string };
  // False on a page whose comments no task is made of: the copy of a
  // personal page, and that page while it is shared (ADR-0379 decision
  // 10).
  makesTasks?: boolean;
}

// The most characters a conversation is on (ADR-0379 decision 1).
const MAX_QUOTE = 2000;

const onWords = (read?: OpenThreads) =>
  !!read?.threads.some((x) => x.place?.start !== undefined);

// The words a new conversation is on, and the body they are in.
interface Chosen {
  place: PlaceDraft;
  body: string;
}

// The small window over the page: the list of what is said about it, a
// conversation being begun, or one that is open.
type View = { page: string; opener: Opener } & (
  | { kind: "list" }
  | { kind: "begin"; words: Range; chosen?: Chosen }
  | { kind: "thread"; id: string; told?: Comment }
);

// The box around some words, for the window that stands beside them.
// Where they are drawn no more it is the last one they had.
const boxAround = (boxes: () => DOMRect[]): Opener["words"] => {
  let last = new DOMRect();
  return {
    getBoundingClientRect: () => {
      const all = boxes();
      if (all.length) {
        const left = Math.min(...all.map((b) => b.left));
        const top = Math.min(...all.map((b) => b.top));
        last = new DOMRect(
          left,
          top,
          Math.max(...all.map((b) => b.right)) - left,
          Math.max(...all.map((b) => b.bottom)) - top,
        );
      }
      return last;
    },
  };
};

const lineAt = (node: Node) =>
  (node instanceof Element ? node : node.parentElement)?.closest<HTMLElement>(
    "[data-block] [data-marks]",
  );

function spotAt(node: Node, offset: number): Spot | undefined {
  const line = lineAt(node);
  const block = line?.closest<HTMLElement>("[data-block]")?.dataset.block;
  return line && block
    ? { block, at: offsetIn(line, node, offset) }
    : undefined;
}

const chosenIn = (
  page: Page,
  { lines, markdown }: ReturnType<typeof layOut>,
  words: Range,
): Chosen | undefined => {
  const from = spotAt(words.startContainer, words.startOffset);
  const to = spotAt(words.endContainer, words.endOffset);
  const at = from && to && stretchOf(lines, from, to);
  const quote = at && markdown.slice(at.start, at.end);
  return quote?.trim()
    ? {
        place: { quote, version: page.version, at: at!.start },
        body: markdown,
      }
    : undefined;
};

// The comments of a page (ADR-0379), for the screen it is drawn in: how
// many conversations are open, their marks over its lines and the small
// window they open in. Nothing where the app has no comments.
export function usePageComments({
  page,
  pages,
  role,
  current,
  saved,
  door,
  go,
}: {
  page: Page;
  pages: Pages;
  role: Role | null;
  // Whether the page is shown as it is now, and not an old version.
  current: boolean;
  // Whether all that is written on it is kept.
  saved: boolean;
  door?: PageDoor;
  go: (page: string) => void;
}) {
  const { comments: env, pageTasks, t: say } = useEnv();
  const on = !!env && !!door;
  const { read, failed, reread } = useComments(page);
  const [root, setRoot] = useState<HTMLElement | null>(null);
  const [view, setView] = useState<View | null>(null);
  const mayComment = on && current && role !== null && role !== "view";

  // The list that was read, with the body its places are in. The page on
  // the screen may be ahead of it, so it is taken when the two are the
  // same version, and followed from there.
  const [held, setHeld] = useState<{ read: OpenThreads; body: string }>();
  const shown = view?.page === page.id ? view : null;
  const begun = shown?.kind === "begin" ? shown.chosen : undefined;

  const lay = useCallback(
    (blocks: Block[]) => layOut(blocks, (id) => pageTitle(pages[id], say)),
    [pages, say],
  );
  // Where each line stands is worked out with every letter typed, so
  // only while there are words to find by it.
  const sought = on && (onWords(read) || onWords(held?.read) || !!begun);
  const laid = useMemo(
    () => (sought ? lay(page.blocks) : undefined),
    [sought, lay, page.blocks],
  );
  if (read && saved && read.version === page.version && held?.read !== read)
    setHeld({ read, body: laid?.markdown ?? "" });

  const marked = useMemo(() => {
    const out: Marked = new Map();
    if (!current || !laid) return out;
    const add = (
      id: string,
      at: { start: number; end: number },
      follow: ReturnType<typeof carry>,
    ) => {
      const now = follow(at);
      const drawn: Drawn[] = now ? drawnOf(laid.lines, now) : [];
      if (now && drawn.length) out.set(id, { start: now.start, drawn });
    };
    if (held?.read.page === page.id) {
      const open = new Set(read?.threads.map((x) => x.id));
      const follow = carry(held.body, laid.markdown);
      for (const { id, place } of held.read.threads)
        if (open.has(id) && place?.start !== undefined && place.end)
          add(id, { start: place.start, end: place.end }, follow);
    }
    if (begun) {
      const { at, quote } = begun.place;
      add(
        "",
        { start: at, end: at + quote.length },
        carry(begun.body, laid.markdown),
      );
    }
    return out;
  }, [current, held, read, page.id, laid, begun]);
  // As they are drawn now, for what is asked later than it is made.
  const latest = useRef({ root, marked });
  useEffect(() => {
    latest.current = { root, marked };
  });

  const close = (was: View) => setView((now) => (now === was ? null : now));
  const [bubble, setBubble] = useState<HTMLButtonElement | null>(null);
  const toggleList = () => {
    if (shown?.kind === "list") return setView(null);
    if (bubble)
      setView({
        kind: "list",
        page: page.id,
        opener: { element: bubble },
      });
  };

  // A conversation opens beside its words where they are drawn, and
  // under the bubble at the top where it has none.
  const openThread = useCallback(
    (id: string, more: { told?: Comment; bring?: boolean } = {}) => {
      const { root, marked } = latest.current;
      const back = bubble ?? undefined;
      const drawn = marked.get(id)?.drawn;
      const line = root && drawn && lineOf(root, drawn);
      if (line && more.bring) line.scrollIntoView?.({ block: "center" });
      const element = line ?? back;
      if (!element) return;
      setView({
        kind: "thread",
        page: page.id,
        id,
        told: more.told,
        opener: line
          ? {
              element,
              back: more.bring || !line.isContentEditable ? back : undefined,
              words: boxAround(() => {
                const now = latest.current;
                const at = now.marked.get(id)?.drawn;
                return now.root && at ? boxesOf(now.root, at) : [];
              }),
            }
          : { element },
      });
    },
    [page.id, bubble],
  );

  // Opens the page at the comment a notice names, once the marks its
  // window stands beside are drawn.
  const openAt = door?.openAt;
  const openedAt = useRef<PageDoor["openAt"]>(undefined);
  const ready = !!read && (held?.read === read || !saved);
  useEffect(() => {
    if (!openAt || !ready || !root || openedAt.current === openAt) return;
    openedAt.current = openAt;
    const { comment } = openAt;
    const thread =
      read?.comments.find((c) => c.id === comment)?.thread ?? comment;
    setTimeout(() => openThread(thread, { bring: true }));
  }, [openAt, ready, root, read, openThread]);

  const begin = (words: Range) => {
    const line = lineAt(words.startContainer);
    if (!line) return;
    const range = words.cloneRange();
    setView({
      kind: "begin",
      page: page.id,
      words: range,
      chosen: saved ? chosenIn(page, lay(page.blocks), range) : undefined,
      opener: {
        element: line,
        back: line.isContentEditable ? undefined : (bubble ?? undefined),
        words: boxAround(() =>
          [...range.getClientRects()].filter((r) => r.width > 0),
        ),
      },
    });
  };
  const sendFirst = async (
    was: View & { kind: "begin" },
    body: string,
  ): Promise<CommentWord | undefined> => {
    if (!env || !door) return undefined;
    let { chosen } = was;
    if (!chosen) {
      // What was typed just before is part of the body they are in.
      const kept = await door.saved();
      if (!kept) return "comment.unsaved";
      chosen = chosenIn(kept, lay(kept.blocks), was.words);
      if (!chosen) return "comment.wordsGone";
    }
    if ([...chosen.place.quote].length > MAX_QUOTE) return "comment.wordsLong";
    try {
      const made = await env.port.addComment(page.id, {
        body,
        place: chosen.place,
      });
      await reread();
      // Beside the words it was begun on, and not where they are found
      // next: they may be drawn a moment later.
      setView((now) =>
        now === was
          ? {
              kind: "thread",
              page: was.page,
              id: made.thread,
              told: made,
              opener: was.opener,
            }
          : now,
      );
      return undefined;
    } catch (error) {
      const why = whyNot(error);
      if (why === "comment.wordsGone") await door.reread().catch(() => {});
      return why;
    }
  };

  const beginTask = useRef<((from: FromComment) => void) | null>(null);
  const takeTasks = useCallback((begin: typeof beginTask.current) => {
    beginTask.current = begin;
  }, []);
  const mayMakeTask =
    !!pageTasks && door?.makesTasks !== false && current && canEdit(role);
  const makeTask = useCallback(
    (thread: string, first: Comment) => {
      setView(null);
      beginTask.current?.({
        text: plain(inlineIn(first.body).replace(/<br>/g, "\n")),
        origin: `comment/${page.id}/${first.id}`,
        block: latest.current.marked.get(thread)?.drawn[0].block,
      });
    },
    [page.id],
  );

  const windowOf = (view: View) => {
    if (!env) return null;
    const shared = {
      opener: view.opener,
      close: () => close(view),
    };
    if (view.kind === "list")
      return (
        <SmallWindow key="list" label={env.t("comment.all")} {...shared}>
          <CommentsList
            page={page.id}
            threads={read?.threads}
            failed={failed}
            revision={read?.revision}
            mayComment={mayComment}
            open={(thread: Thread) => openThread(thread.id, { bring: true })}
            changed={() => void reread()}
          />
        </SmallWindow>
      );
    if (view.kind === "begin")
      return (
        <SmallWindow key="begin" label={env.t("comment.make")} {...shared}>
          <CommentBox
            about={`new/${page.id}`}
            store={env.port}
            label={env.t("comment.write")}
            sendLabel={env.t("comment.send")}
            autoFocus
            send={(body) => sendFirst(view, body)}
          />
        </SmallWindow>
      );
    return (
      <SmallWindow
        key={`thread ${view.id}`}
        label={env.t("comment.all")}
        {...shared}
      >
        <Conversation
          page={page.id}
          id={view.id}
          known={read?.threads.find((x) => x.id === view.id)}
          revision={read?.revision}
          told={view.told}
          mayComment={mayComment}
          mayManage={current && role === "manage"}
          go={go}
          changed={() => void reread()}
          makeTask={
            mayMakeTask ? (first) => makeTask(view.id, first) : undefined
          }
        />
      </SmallWindow>
    );
  };

  if (!on) return null;
  return {
    label: env.t("comment.all"),
    open: read?.threads.length ?? page.commentsState?.open ?? 0,
    listOpen: shown?.kind === "list",
    bubbleRef: setBubble,
    toggleList,
    // The page's lines with the marks over them.
    over: (lines: ReactNode) => (
      <CommentLinkProvider
        value={{ begin: mayComment ? begin : undefined, takeTasks }}
      >
        <CommentMarks
          marked={marked}
          active={
            shown?.kind === "thread"
              ? shown.id
              : shown?.kind === "begin"
                ? ""
                : undefined
          }
          press={(id) => id && openThread(id)}
          rootRef={setRoot}
        >
          {lines}
        </CommentMarks>
      </CommentLinkProvider>
    ),
    window: shown && windowOf(shown),
  };
}
