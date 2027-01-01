import {
  Fragment,
  type KeyboardEvent,
  type ReactNode,
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { linkTo } from "../../lib/references";
import { cn } from "../../lib/class-names";
import { BotCursorTag } from "../bot/cursor-tag";
import {
  type People,
  PersonCursor,
  usePeople,
} from "../cursors/people-cursors";
import { type BotBlockActions, focusAbove } from "../bot/bot-block";
import {
  caretOffset,
  caretRect,
  collapsed,
  escapeHtml,
  placeCaret,
  rangeOf,
  splitAtCaret,
  textLength,
} from "../editor/caret";
import { block, newId, plain } from "../editor/blocks";
import {
  addColumns,
  collectionOf,
  columnOf,
  columnsOf,
  drawnLines,
  groupsOf,
  isMark,
  settle as settleLines,
  toColumn,
} from "../editor/columns";
import { composing } from "../editor/composing";
import { FormatBubble } from "../editor/format-bubble";
import { tableAt } from "../editor/table";
import { useReferences } from "../editor/reference-menu";
import {
  SlashMenu,
  type SlashChoice,
  type SlashExtra,
} from "../editor/slash-menu";
import { typing, useTyping } from "../editor/typing";
import { type FromComment, useCommentLink } from "../comments/context";
import { useEnv } from "../env/env";
import { SendingLine } from "../files/sending-line";
import { type Sending, uploadsOf, useUploads } from "../files/upload";
import { useFiles } from "../files/use-files";
import { useKeeps } from "../files/use-keeps";
import type { Block, Page, TaskDraft, ViewType } from "../port/model";
import { codeOf, refusalOf } from "../port/port";
import { cut, MAX_TITLE, taskOf } from "../task/draft";
import { madeAs } from "../task/made-as";
import { QuestionCard } from "../task/question";
import { DraftLine, TaskLine } from "../task/task-line";
import { refuseSending, sentAs, takeToSend } from "../window/sending";
import { useDrafts } from "../task/use-drafts";
import { useOpened } from "../task/use-opened";
import { usePageTasks } from "../task/use-page-tasks";
import { AuthorMark, BlockLine } from "./block-line";
import { CARET, CONTINUES, SHORTCUTS, TEXTUAL } from "./kinds";
import { RowHandles } from "./row-handles";
import { useDrag } from "./use-drag";
import { pastedLines, usePick } from "./use-pick";

// What the body does to the page around it: each call is one change
// the app keeps through its port.
export interface BlocksActions {
  go: (id: string) => void;
  setBlocks: (blocks: Block[]) => void;
  setView: (view: ViewType) => void;
  // Makes a page inside this one and answers its ID.
  createPage: (title: string) => string | Promise<string>;
  // Opens Ctrl+K to pick the page a line names; it is given the page's
  // ID, or the title of a page to make.
  pickPage: (done: (picked: string | { title: string }) => void) => void;
  focusTitle: () => void;
}

// A drag of files, as React or the browser tells it.
type FileDrag = Pick<
  globalThis.DragEvent,
  "defaultPrevented" | "preventDefault" | "target"
> & { dataTransfer: DataTransfer };

// How long the page says that it took no file.
const NO_FILES_MS = 6000;

const refused4xx = (error: unknown) =>
  !!error &&
  typeof error === "object" &&
  "status" in error &&
  typeof error.status === "number" &&
  error.status >= 400 &&
  error.status < 500;

interface Slash {
  blockId: string;
  // Where the slash is in the line's text.
  at: number;
  query: string;
  rect: DOMRect;
  chosen: number;
}

// The body of a page: lines written in place. Enter starts a line,
// Backspace at a line's start joins it to the one above, / opens the
// commands, and a line is dragged by the handle its hover shows.
export function Blocks({
  page,
  readOnly,
  titleOf,
  bot,
  extras,
  actions,
  botActions,
  stamp,
  people,
}: {
  page: Page;
  readOnly: boolean;
  // The title a page line shows for the page it names.
  titleOf: (id: string) => string | undefined;
  // The bot a / command hands a task to; with none, the command is
  // left out.
  bot?: string;
  extras?: SlashExtra[];
  actions: BlocksActions;
  botActions: BotBlockActions;
  // Moves as the page is brought back from its history, which may bring
  // back the files its lines name: each is asked again.
  stamp?: number;
  people?: People;
}) {
  const env = useEnv();
  const { t, viewer, omit, tasks: taskEnv, marks, comments } = env;
  const filePort = env.files;
  const keeps = useKeeps(filePort);
  const link = useCommentLink();
  const ty = useTyping();
  const refs = useRef(new Map<string, HTMLDivElement | null>());
  const focusNext = useRef<{ id: string; at: number | "start" | "end" } | null>(
    null,
  );
  const others = usePeople(people, page.blocks, titleOf, refs, readOnly);
  const [slash, setSlash] = useState<Slash | null>(null);
  // The file dialog the / menu opens, and the line its files go after.
  const chooser = useRef<HTMLInputElement>(null);
  const chooseFor = useRef<string | undefined>(undefined);
  // Files just refused, and the line they were let go on.
  const [noFiles, setNoFiles] = useState<{ after?: string } | null>(null);
  // The line whose menu is open from the keyboard (Ctrl+/).
  const [menuFor, setMenuFor] = useState<string | null>(null);
  const blocks = drawnLines(page.blocks);
  const {
    tasks,
    whole,
    questions,
    failed: tasksUnread,
    put,
    reread,
  } = usePageTasks(page.id, blocks);
  // Of the lines that name a page the app does not hold, which is no
  // task either, the port says whether the person may read it.
  const read = useOpened(
    whole
      ? [
          ...new Set(
            blocks.flatMap((b) =>
              b.type === "page" &&
              b.ref &&
              !tasks.has(b.ref) &&
              titleOf(b.ref) === undefined
                ? [b.ref]
                : [],
            ),
          ),
        ]
      : [],
  );
  const { files, put: putFile } = useFiles(
    filePort,
    [
      ...new Set(
        blocks.flatMap((b) =>
          b.type === "page" && b.ref && !tasks.has(b.ref) ? [b.ref] : [],
        ),
      ),
    ],
    stamp,
  );
  const sendings = useUploads(filePort).filter(
    (s) => s.host === page.id && "parent" in s.target && !s.folder,
  );
  const drafts = useDrafts(page.id);
  // Until the tasks are read, a page line may yet be a task's.
  const known = !taskEnv || whole || tasksUnread;
  // The page line pressed before then, which is opened once they are.
  const waiting = useRef<string | null>(null);
  const goTo = actions.go;
  useEffect(() => {
    const ref = waiting.current;
    if (!known || !ref) return;
    waiting.current = null;
    if (!tasks.has(ref)) goTo(ref);
  }, [known, tasks, goTo]);
  // The task, or the draft of one, whose window is open, by its line.
  const [opened, setOpened] = useState<string | null>(null);
  // The lines a reader sees: a hidden one, a mark of columns and one of
  // a question the page does not have keep their place among them.
  const drawn = (b: Block) =>
    b.type !== "hidden" &&
    !isMark(b.type) &&
    (b.type !== "question" || !!questions?.has(b.ref ?? ""));
  const seen = blocks.filter(drawn);
  // The places a line is moved through: a mark is one, so that a line
  // goes into a column and out of it.
  const places = blocks.filter((b) => drawn(b) || isMark(b.type));
  const set = (next: Block[]) =>
    actions.setBlocks(
      settleLines(latest.current, next).map((b) =>
        b.type === "page" && !b.task && tasks.has(b.ref ?? "")
          ? { ...b, task: true }
          : b,
      ),
    );
  // A page just linked may be a task, whose title stays out of the body
  // (ADR-0377 decision 9): it is written without one until the port says
  // it is a page and no task.
  const askTask = async (ref: string) => {
    if (!taskEnv) return;
    try {
      put(await taskEnv.port.getTask(ref));
    } catch (error) {
      if (codeOf(error) !== "cowork.task" || writable.current !== page.id)
        return;
      const next = latest.current.map((b) =>
        b.type === "page" && b.ref === ref && b.task
          ? { ...b, task: undefined, source: undefined }
          : b,
      );
      latest.current = next;
      set(next);
    }
  };
  // The page's lines as they stand when a page that is asked for comes
  // back, which is later than the line it was asked from.
  const latest = useRef(blocks);
  useLayoutEffect(() => {
    latest.current = blocks;
  });
  // Puts a line after another, or in its place where that holds no
  // words.
  const insertAt = (after: string, made: Block, replace: boolean) => {
    const now = latest.current;
    const at = now.findIndex((x) => x.id === after);
    const next = [...now];
    if (at < 0) next.push(made);
    else if (replace) next.splice(at, 1, { ...made, id: after });
    else next.splice(at + 1, 0, made);
    set(next);
    return next;
  };

  const root = useRef<HTMLDivElement>(null);
  // Takes lines out. The caret goes to the end of the line above them,
  // or of the one below where they were the first.
  const removeLines = (ids: string[]) => {
    const gone = (b: Block) => ids.includes(b.id);
    const left = blocks.filter((b) => !gone(b));
    if (!left.some(drawn)) left.push(block("p", viewer));
    const near = [
      ...blocks.slice(0, blocks.findIndex(gone)).reverse(),
      ...blocks.slice(blocks.findLastIndex(gone) + 1),
      left.at(-1)!,
    ].find((b) => TEXTUAL.includes(b.type) && !gone(b));
    drag.change(left);
    if (near) focus(near.id, "end");
  };
  const pick = usePick({
    root,
    blocks,
    seen,
    readOnly,
    titleOf: (id) => titleOf(id) ?? "",
    change: (next) => drag.change(next),
    remove: removeLines,
  });
  const drag = useDrag({
    root,
    page: blocks === page.blocks ? page : { ...page, blocks },
    readOnly,
    viewer,
    picked: pick.ids,
    setBlocks: set,
    focus: (id, at) => focus(id, at),
  });
  // The line of a task just sent, which takes the focus of its draft.
  const focusTask = useRef<string | null>(null);
  useLayoutEffect(() => {
    if (!focusTask.current) return;
    const line = root.current?.querySelector<HTMLElement>(
      `[data-block="${focusTask.current}"] [data-task-line]`,
    );
    if (!line) return;
    focusTask.current = null;
    line.focus();
  });

  // The line a draft stands after: the one it was begun at, or the one
  // that says the same where the body was read again, or the last.
  const standsAfter = (draft: TaskDraft, lines: Block[]) => {
    const { id, text, at } = draft.after;
    const held = lines.find((b) => b.id === id);
    if (held) return held;
    // Of several lines that say the same, an empty one above all, the
    // nearest to where it was.
    const alike = lines
      .map((line, i) => ({ line, off: Math.abs(i - at) }))
      .filter(({ line }) => TEXTUAL.includes(line.type))
      .filter(({ line }) => plain(line.text) === text)
      .sort((a, b) => a.off - b.off);
    return alike[0]?.line ?? lines[Math.min(at, lines.length - 1)];
  };
  const placeOf = (b: Block): TaskDraft["after"] => ({
    id: b.id,
    text: plain(b.text),
    at: blocks.findIndex((x) => x.id === b.id),
  });
  const beginTask = (after: Block, title: string, origin?: string) => {
    if (!drafts.writer) return;
    const draft: TaskDraft = {
      id: newId("task"),
      writer: drafts.writer,
      page: page.id,
      after: placeOf(after),
      title: cut(title.replace(/\s+/g, " ").trim(), MAX_TITLE),
      assignee: viewer,
      text: "",
      buttons: [],
      ...(origin && { origin }),
    };
    drafts.keep(draft);
    setOpened(draft.id);
  };
  // The words stay in their line, and the task stands under it.
  const taskOfWords = (words: string, line: HTMLElement) => {
    const id = line.closest<HTMLElement>("[data-block]")?.dataset.block;
    const after = latest.current.find((b) => b.id === id);
    if (after) beginTask(after, words);
  };
  // One begun from a comment stands under the comment's words, or at the
  // end where it is about the page.
  const taskOfComment = useRef<(from: FromComment) => void>(() => {});
  useLayoutEffect(() => {
    taskOfComment.current = ({ title, origin, block: id }) => {
      const after = blocks.find((b) => b.id === id) ?? blocks.at(-1);
      if (after) beginTask(after, title, origin);
    };
  });
  const takeTasks = link?.takeTasks;
  useEffect(() => {
    if (readOnly || !takeTasks) return;
    takeTasks((from) => taskOfComment.current(from));
    return () => takeTasks(null);
  }, [readOnly, takeTasks]);
  // Puts the line of the task a draft was sent as where the draft stood.
  const settleDraft = (draft: TaskDraft, ref: string) => {
    const after = standsAfter(draft, latest.current);
    const made = block("page", viewer, "", { ref, task: true });
    const empty = after?.type === "p" && after.text === "";
    insertAt(after?.id ?? "", made, empty);
    drafts.drop(draft.id);
    return empty ? after.id : made.id;
  };
  // The page whose lines can be written here now, if any.
  const writable = useRef<string | null>(null);
  useLayoutEffect(() => {
    writable.current = readOnly ? null : page.id;
    return () => {
      writable.current = null;
    };
  }, [readOnly, page.id]);
  // The page may be written in while a task is on its way.
  const settle = useRef(settleDraft);
  useLayoutEffect(() => {
    settle.current = settleDraft;
  });
  // The pages a line or a draft names already, none of which is the task
  // of a send that got no answer.
  const named = () =>
    new Set(
      [
        ...latest.current.map((b) => b.ref),
        ...drafts.drafts.map((d) => d.sent),
      ].filter((ref) => ref !== undefined),
    );
  const sendTask = async (draft: TaskDraft) => {
    if (!taskEnv || !takeToSend(draft.id)) return;
    const tried = { ...draft, tried: draft.tried ?? Date.now() };
    try {
      let task =
        draft.tried === undefined
          ? undefined
          : await madeAs(taskEnv.port, draft, viewer, named());
      if (!task) {
        // Kept before it goes: the page may be left before the answer.
        await drafts.keep(tried);
        task = await taskEnv.port.createTask(taskOf(draft));
      }
      // The page was left, or shows an old version, by the time it was
      // sent: its line is put in when the page can next be written.
      if (writable.current !== draft.page) {
        drafts.keep({ ...tried, sent: task.page });
        sentAs(draft.id, task.page);
        return;
      }
      put(task);
      setOpened(null);
      focusTask.current = settle.current(draft, task.page);
    } catch (error) {
      // garam answered that it made nothing.
      if (refused4xx(error)) drafts.keep({ ...draft, tried: undefined });
      refuseSending(draft.id, refusalOf(error));
    }
  };
  // The drafts whose send got no answer before this screen was drawn are
  // looked for once; sending one looks again.
  const looked = useRef(new Set<string>());
  const lost = drafts.drafts.filter(
    (d) => d.tried !== undefined && !d.sent && !drafts.sending.has(d.id),
  );
  const look = useRef(async () => {});
  useLayoutEffect(() => {
    look.current = async () => {
      if (!taskEnv || readOnly) return;
      const claimed = named();
      for (const d of lost) {
        if (looked.current.has(d.id)) continue;
        looked.current.add(d.id);
        try {
          const task = await madeAs(taskEnv.port, d, viewer, claimed);
          if (!task || !takeToSend(d.id)) continue;
          claimed.add(task.page);
          drafts.keep({ ...d, sent: task.page });
          sentAs(d.id, task.page);
        } catch {
          // It stays as it is: sending it asks again.
        }
      }
    };
  });
  const lostIds = lost.map((d) => d.id).join(" ");
  useEffect(() => {
    if (lostIds) void look.current();
  }, [lostIds, readOnly]);
  const sent = drafts.drafts.find((d) => d.sent !== undefined);
  useEffect(() => {
    if (sent?.sent && !readOnly) settle.current(sent, sent.sent);
  }, [sent, readOnly]);

  // A file that is kept takes the place of the line that showed it on its
  // way, and only then is it in the body. Those kept at once go in as one
  // change, in the order they were chosen.
  const arrived = sendings
    .filter((s) => s.state === "done")
    .map((s) => s.key)
    .join(" ");
  const settleFiles = () => {
    const store = uploadsOf(filePort!);
    const next = [...latest.current];
    // The line the last file put after each line stands on.
    const last = new Map<string | null, string>();
    for (const s of sendings.filter((x) => x.state === "done")) {
      const made = s.file!;
      putFile(made.page, made);
      if (next.some((b) => b.ref === made.page)) {
        store.drop(s.key);
        continue;
      }
      const after = last.get(s.after) ?? s.after;
      const at = next.findIndex((x) => x.id === after);
      const on = next[at];
      const empty = on?.type === "p" && on.text === "";
      const line = block("page", viewer, "", {
        ref: made.page,
        // The file's name, which a bot reads in the body; the tree may
        // not hold the new page yet.
        source: { markdown: linkTo(s.name, made.page), place: 0 },
      });
      const id = empty ? on.id : line.id;
      if (at < 0) next.push(line);
      else next.splice(empty ? at : at + 1, empty ? 1 : 0, { ...line, id });
      last.set(s.after, id);
      store.placed(s.key, id);
    }
    set(next);
  };
  const settleKept = useRef(settleFiles);
  useLayoutEffect(() => {
    settleKept.current = settleFiles;
  });
  useEffect(() => {
    if (arrived && !readOnly) settleKept.current();
  }, [arrived, readOnly]);

  const taskChanged = useCallback(
    (task?: Parameters<typeof put>[0]) => {
      if (task) put(task);
      else void reread();
    },
    [put, reread],
  );

  useLayoutEffect(() => {
    const want = focusNext.current;
    if (!want) return;
    const el = refs.current.get(want.id);
    if (el) {
      placeCaret(el, want.at);
      focusNext.current = null;
    }
  });

  const focus = (id: string, at: number | "start" | "end") => {
    focusNext.current = { id, at };
  };

  const replace = (id: string, patch: Partial<Block>) =>
    set(blocks.map((b) => (b.id === id ? { ...b, ...patch, by: viewer } : b)));

  const references = useReferences({
    lineOf: (id) => refs.current.get(id) ?? null,
    put: (id, text, caret) => {
      replace(id, { text });
      focus(id, caret);
    },
  });

  const onInput = (b: Block, html: string) => {
    if (b.type === "p") {
      const text = plain(html);
      if (text === "---") {
        const index = blocks.indexOf(b);
        const next = [...blocks];
        const after = block("p", viewer);
        next.splice(
          index,
          1,
          { ...b, type: "divider", text: "", by: viewer },
          after,
        );
        set(next);
        focus(after.id, "start");
        return;
      }
      for (const [pattern, type] of SHORTCUTS) {
        if (pattern.test(text)) {
          const stripped = html.replace(
            /^(#{1,3}|[-*]|1[.)]|\[\s?\]|>)(\s|&nbsp;)/,
            "",
          );
          replace(b.id, { type, text: stripped });
          focus(b.id, "start");
          return;
        }
      }
    }
    replace(b.id, { text: html });
    const el = refs.current.get(b.id);
    if (!el) return;
    const caret = caretOffset(el);
    const line = el.textContent ?? "";
    if (slash && slash.blockId === b.id) {
      if (caret <= slash.at || line[slash.at] !== "/") setSlash(null);
      else
        setSlash({
          ...slash,
          query: line.slice(slash.at + 1, caret),
          chosen: 0,
        });
      return;
    }
    references.follow(b.id, el);
    if (
      line[caret - 1] === "/" &&
      (caret === 1 || /\s/.test(line[caret - 2]))
    ) {
      const rect = caretRect();
      if (rect)
        setSlash({ blockId: b.id, at: caret - 1, query: "", rect, chosen: 0 });
    }
  };

  // Takes the typed "/command" out of its line before the command runs.
  const dropSlashText = (s: Slash): Block | undefined => {
    const el = refs.current.get(s.blockId);
    const b = blocks.find((x) => x.id === s.blockId);
    if (!el || !b) return undefined;
    // The menu has not heard of the character being composed.
    const caret = caretOffset(el);
    const to = composing.finish() ? caret : 0;
    rangeOf(el, s.at, Math.max(to, s.at + 1 + s.query.length)).deleteContents();
    const html = el.innerHTML === "<br>" ? "" : el.innerHTML;
    return { ...b, text: html };
  };

  const runSlash = (choice: SlashChoice) => {
    const s = slash;
    const b = s && dropSlashText(s);
    // Last: a character ended just now has the menu follow it.
    setSlash(null);
    if (!b) return;
    const index = blocks.findIndex((x) => x.id === b.id);
    const emptyLine = plain(b.text).trim() === "";
    const base = blocks.map((x) => (x.id === b.id ? b : x));
    const place = (made: Block) => {
      const next = [...base];
      if (emptyLine) next.splice(index, 1, { ...made, id: b.id });
      else next.splice(index + 1, 0, made);
      set(next);
      return emptyLine ? b.id : made.id;
    };
    switch (choice.kind) {
      case "block": {
        if (choice.type === "divider" || choice.type === "canvas") {
          // A line that holds no text is followed by one that does, so
          // writing goes on below it.
          const line = block("p", viewer);
          const next = [...base];
          next.splice(
            emptyLine ? index : index + 1,
            emptyLine ? 1 : 0,
            block(
              choice.type,
              viewer,
              "",
              choice.type === "canvas" ? { strokes: [] } : {},
            ),
            line,
          );
          set(next);
          focus(line.id, "start");
          return;
        }
        const id = place(block(choice.type, viewer));
        focus(id, "start");
        return;
      }
      case "columns": {
        const made = addColumns(base, b.id, choice.count, viewer);
        set(made.blocks);
        focus(made.first, "start");
        return;
      }
      case "view": {
        // The pages inside are placed where the view was asked for, and
        // stay where they were when that is in a column.
        if (columnOf(base, b.id))
          set(emptyLine ? base.filter((x) => x.id !== b.id) : base);
        else {
          const made = collectionOf(base) ?? block("collection", viewer);
          const next = base.filter((x) => x !== made);
          const here = next.findIndex((x) => x.id === b.id);
          next.splice(emptyLine ? here : here + 1, emptyLine ? 1 : 0, made);
          if (next.at(-1) === made) next.push(block("p", viewer));
          set(next);
          focus(next[next.indexOf(made) + 1].id, "start");
        }
        actions.setView(choice.view);
        return;
      }
      case "link": {
        // The line keeps its place while Ctrl+K picks the page.
        set(base);
        actions.pickPage((picked) => {
          void Promise.resolve(
            typeof picked === "string"
              ? picked
              : actions.createPage(picked.title),
          ).then((ref) => {
            const known = typeof picked !== "string" || !taskEnv;
            const next = insertAt(
              b.id,
              block("page", viewer, "", {
                ref,
                ...(!known && { task: true }),
              }),
              emptyLine,
            );
            if (known) return;
            // The answer may come before the page is drawn again.
            latest.current = next;
            void askTask(ref);
          });
        });
        return;
      }
      case "subpage": {
        void Promise.resolve(actions.createPage(choice.title ?? "")).then(
          (id) => {
            insertAt(b.id, block("page", viewer, "", { ref: id }), emptyLine);
            actions.go(id);
          },
        );
        return;
      }
      case "task": {
        // The words of the command leave the line; the draft is not in
        // the body.
        set(base);
        beginTask(b, "");
        return;
      }
      case "extra": {
        set(base);
        choice.run((ref, name) =>
          insertAt(
            b.id,
            // Its name, as the tree may not hold what was made yet.
            block("page", viewer, "", {
              ref,
              source: { markdown: linkTo(name, ref), place: 0 },
            }),
            emptyLine,
          ),
        );
        return;
      }
      case "file": {
        set(base);
        chooseFor.current = b.id;
        // Still within the key or the click that chose the line, which
        // the engine asks of a file dialog.
        chooser.current?.click();
        return;
      }
      case "bot": {
        place(
          block("bot", viewer, "", {
            bot: { who: choice.bot, ask: "", state: "asking" },
          }),
        );
        return;
      }
    }
  };

  // Where the caret goes coming to a line from below: a table's last
  // cell, and else the line.
  const lineEnd = (b: Block) => {
    const line = refs.current.get(b.id)!;
    const cells = line.closest("table")?.querySelectorAll("[role=textbox]");
    return b.type === "table" && cells
      ? (cells[cells.length - 1] as HTMLElement)
      : line;
  };

  const onKey = (b: Block, index: number, e: KeyboardEvent<HTMLDivElement>) => {
    if (e.nativeEvent.isComposing || e.keyCode === 229) return;
    const el = e.currentTarget;
    if (references.onKey(e)) return;
    if (slash && slash.blockId === b.id) {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        setSlash({
          ...slash,
          chosen: slash.chosen + (e.key === "ArrowDown" ? 1 : -1),
        });
        return;
      }
      if (e.key === "Enter") {
        e.preventDefault();
        document.dispatchEvent(new CustomEvent("slash-choose"));
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        setSlash(null);
        return;
      }
    }
    if (pick.fromLine(b.id, e)) return;
    // The line's handle and checkbox are out of the Tab order: one Tab
    // stop a line. Ctrl+/ opens the handle's menu and Ctrl+Enter ticks
    // a to-do, from the line itself.
    if ((e.ctrlKey || e.metaKey) && (e.key === "/" || e.code === "Slash")) {
      e.preventDefault();
      setMenuFor(b.id);
      return;
    }
    if ((e.ctrlKey || e.metaKey) && e.key === "Enter" && b.type === "todo") {
      e.preventDefault();
      replace(b.id, { checked: !b.checked });
      return;
    }
    if (e.altKey && (e.key === "ArrowUp" || e.key === "ArrowDown")) {
      e.preventDefault();
      const at = caretOffset(el);
      move(b.id, e.key === "ArrowUp" ? -1 : 1);
      focus(b.id, at);
      return;
    }
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      if (b.text === "" && b.type !== "p") {
        replace(b.id, { type: "p" });
        focus(b.id, "start");
        return;
      }
      const [before, after] = splitAtCaret(el);
      const made = block(
        CONTINUES.includes(b.type) ? b.type : "p",
        viewer,
        after,
      );
      const next = [...blocks];
      next.splice(index, 1, { ...b, text: before, by: viewer }, made);
      set(next);
      focus(made.id, "start");
      return;
    }
    if (e.key === "Backspace" && collapsed() && caretOffset(el) === 0) {
      if (b.type !== "p") {
        e.preventDefault();
        replace(b.id, { type: "p" });
        focus(b.id, "start");
        return;
      }
      const prev = seen[seen.indexOf(b) - 1];
      if (!prev) return;
      e.preventDefault();
      // At a column's edge nothing is joined and no mark goes: an empty
      // line leaves, and the caret goes up.
      if (
        blocks.slice(blocks.indexOf(prev), index).some((x) => isMark(x.type))
      ) {
        if (b.text === "") set(blocks.filter((x) => x.id !== b.id));
        focus(prev.id, "end");
        return;
      }
      // A table with words in it is not deleted from the line under it:
      // the caret goes into its last cell, and an empty line leaves.
      if (prev.type === "table" && prev.rows?.flat().some((c) => plain(c))) {
        if (b.text === "") set(blocks.filter((x) => x.id !== b.id));
        placeCaret(lineEnd(prev), "end");
        return;
      }
      if (!TEXTUAL.includes(prev.type)) {
        set(blocks.filter((x) => x.id !== prev.id));
        focus(b.id, "start");
        return;
      }
      const join = plain(prev.text).length;
      const next = blocks
        .filter((x) => x.id !== b.id)
        .map((x) =>
          x.id === prev.id ? { ...x, text: x.text + b.text, by: viewer } : x,
        );
      set(next);
      focus(prev.id, join);
      return;
    }
    if (e.key === "ArrowUp" && collapsed() && caretOffset(el) === 0) {
      const prev = blocks
        .slice(0, index)
        .reverse()
        .find((x) => CARET.includes(x.type));
      if (prev) {
        e.preventDefault();
        placeCaret(lineEnd(prev), "end");
      } else if (seen[0] === b) {
        e.preventDefault();
        actions.focusTitle();
      }
      return;
    }
    if (
      e.key === "ArrowDown" &&
      collapsed() &&
      caretOffset(el) === textLength(el)
    ) {
      const next = blocks.slice(index + 1).find((x) => CARET.includes(x.type));
      if (next) {
        e.preventDefault();
        placeCaret(refs.current.get(next.id)!, "start");
      }
    }
  };

  // Closes the field of a bot nobody was asked in, and puts the caret
  // where the person was writing.
  const closeAsk = (b: Block) => {
    set(blocks.filter((x) => x.id !== b.id));
    focusAbove(blocks, b.id, actions.focusTitle);
  };

  // Moves a line one place up or down: the keyboard's way to do what a
  // drag does (Alt+↑, Alt+↓, or the handle's menu).
  const move = (id: string, by: -1 | 1) => {
    const line = places.find((x) => x.id === id);
    const near = line && places[places.indexOf(line) + by];
    if (!near) return;
    // The place of the pages inside passes a whole group of columns.
    const group =
      line.type === "collection" &&
      groupsOf(blocks).find((g) => blocks[by > 0 ? g.open : g.close] === near);
    const past = group ? blocks[by > 0 ? group.close : group.open] : near;
    const next = blocks.filter((x) => x !== line);
    next.splice(next.indexOf(past) + (by > 0 ? 1 : 0), 0, line);
    set(next);
  };

  const pasteLines = (index: number, lines: string[]) => {
    const made: Block[] = [];
    for (let i = 0; i < lines.length; i++) {
      const table = tableAt(lines, i);
      if (table) {
        const { rows, align } = table;
        made.push(block("table", viewer, "", { rows, align }));
        i += table.length - 1;
      } else
        made.push(
          block(
            "p",
            viewer,
            lines[i].replace(/&/g, "&amp;").replace(/</g, "&lt;"),
          ),
        );
    }
    // A table pasted on an empty line takes its place.
    const on = blocks[index];
    const takes = made[0]?.type === "table" && on.type === "p" && !on.text;
    const next = [...blocks];
    next.splice(takes ? index : index + 1, takes ? 1 : 0, ...made);
    set(next);
    if (made.length) focus(made[made.length - 1].id, "end");
  };

  // Lines copied from a page come after this one, or in its place where
  // it says nothing.
  const pasteOwn = (b: Block, data: DataTransfer) => {
    const made = pastedLines(data, viewer).filter(
      (x) => x.type === "question" || drawn(x),
    );
    if (!made.length) return false;
    const next = [...blocks];
    const empty = b.type === "p" && b.text === "";
    next.splice(blocks.indexOf(b) + (empty ? 0 : 1), empty ? 1 : 0, ...made);
    drag.change(next);
    const last = made.findLast((x) => TEXTUAL.includes(x.type));
    if (last) focus(last.id, "end");
    return true;
  };

  // Files dropped or pasted are sent, each shown after the line they
  // landed on, or at the end.
  const takesFiles = !readOnly && !!filePort && keeps;
  const addFiles = (chosen: File[], after?: string) => {
    if (readOnly || !chosen.length) return;
    if (!filePort || !keeps) return setNoFiles({ after });
    const line = after ?? latest.current.at(-1)?.id ?? null;
    uploadsOf(filePort).add(
      chosen.map((blob) => ({
        host: page.id,
        after: line,
        target: { parent: page.id },
        blob,
        who: env.signedIn,
      })),
    );
  };
  const filesOver = (e: FileDrag) => {
    if (!e.dataTransfer.types.includes("Files")) return;
    // A file let go over a page that does not take it would otherwise
    // be opened by the browser in the page's place. With "none" the
    // drop is never told, and nothing could say why.
    e.preventDefault();
    e.dataTransfer.dropEffect = readOnly ? "none" : "copy";
  };
  const dropFiles = (e: FileDrag) => {
    if (e.defaultPrevented || !e.dataTransfer.files.length) return;
    e.preventDefault();
    const row = (e.target as HTMLElement).closest<HTMLElement>("[data-block]");
    addFiles([...e.dataTransfer.files], row?.dataset.block);
  };

  // The empty space around the lines is the page too: a file let go
  // there goes to the end.
  const onArea = useRef({ filesOver, dropFiles });
  useLayoutEffect(() => {
    onArea.current = { filesOver, dropFiles };
  });
  useEffect(() => {
    const area = root.current?.closest<HTMLElement>("[data-page-area]");
    if (!area) return;
    // The lines' own handlers run after, at React's root.
    const outside = (e: globalThis.DragEvent) =>
      !root.current?.contains(e.target as Node) && !!e.dataTransfer;
    const over = (e: globalThis.DragEvent) => {
      if (outside(e)) onArea.current.filesOver(e as FileDrag);
    };
    const drop = (e: globalThis.DragEvent) => {
      if (outside(e)) onArea.current.dropFiles(e as FileDrag);
    };
    area.addEventListener("dragover", over);
    area.addEventListener("drop", drop);
    return () => {
      area.removeEventListener("dragover", over);
      area.removeEventListener("drop", drop);
    };
  }, []);
  useEffect(() => {
    if (!noFiles) return;
    const timer = setTimeout(() => setNoFiles(null), NO_FILES_MS);
    return () => clearTimeout(timer);
  }, [noFiles]);
  const refusal = (
    <p role="status" className="py-1 text-sm text-muted-foreground">
      {t("noFiles")}
    </p>
  );

  // A numbered line's count, and the line a bot's cursor names as a
  // reader counts them: the bot's own line, which holds no words of the
  // page, is not one.
  const counts = blocks.reduce<{ number: number; line: number }[]>((all, b) => {
    const before = all.at(-1) ?? { number: 0, line: 0 };
    all.push({
      number: b.type === "number" ? before.number + 1 : 0,
      line: before.line + (b.type === "bot" || !drawn(b) ? 0 : 1),
    });
    return all;
  }, []);
  const sendingLine = (s: Sending) => (
    <SendingLine key={s.key} s={s} uploads={uploadsOf(filePort!)} />
  );
  const rows = blocks.map((b, index) => {
    const written = (readOnly ? [] : drafts.drafts)
      .filter((d) => !d.sent && standsAfter(d, blocks) === b)
      .map((d) => (
        <DraftLine
          key={d.id}
          draft={d}
          open={opened === d.id}
          setOpen={(on) => setOpened(on ? d.id : null)}
          keep={(next) =>
            drafts.keep({
              ...next,
              after: placeOf(b),
            })
          }
          discard={() => {
            setOpened(null);
            drafts.drop(d.id);
            if (refs.current.get(b.id)) focus(b.id, "end");
          }}
          send={sendTask}
          sending={drafts.sending.has(d.id)}
          failed={
            drafts.refused.get(d.id) ??
            (d.tried && !drafts.sending.has(d.id) ? "offline" : undefined)
          }
          unkept={drafts.unkept.has(d.id)}
        />
      ));
    if (!drawn(b)) return <Fragment key={b.id}>{written}</Fragment>;
    const task = b.type === "page" ? tasks.get(b.ref ?? "") : undefined;
    const question =
      b.type === "question" ? questions?.get(b.ref ?? "") : undefined;
    const { number, line: lineNo } = counts[index];
    const cell = ty.cells[b.id];
    const line = task ? (
      <TaskLine
        task={task}
        open={opened === b.id}
        setOpen={(on) => setOpened(on ? b.id : null)}
        changed={taskChanged}
      />
    ) : question ? (
      <div className="my-2 max-w-md rounded-lg border p-3 text-sm">
        <QuestionCard
          page={page.id}
          question={question}
          changed={() => void reread()}
        />
      </div>
    ) : (
      <BlockLine
        file={files.get(b.ref ?? "") ?? undefined}
        shut={read.get(b.ref ?? "") === null}
        close={() => closeAsk(b)}
        titleOf={(ref) => titleOf(ref) ?? read.get(ref) ?? undefined}
        actions={
          b.type !== "page" || known
            ? actions
            : {
                ...actions,
                go: (ref) => {
                  waiting.current = ref;
                  setOpened(b.id);
                },
              }
        }
        botActions={botActions}
        b={
          cell && b.rows
            ? {
                ...b,
                // Rows above the cursor's are whole; in its row the
                // cells before it are whole and those after empty.
                rows: b.rows
                  .slice(0, cell.row + 1)
                  .map((r, i) =>
                    i < cell.row
                      ? r
                      : r.map((c, j) =>
                          j < cell.col
                            ? c
                            : j === cell.col
                              ? escapeHtml(plain(c).slice(0, cell.chars))
                              : "",
                        ),
                  ),
              }
            : ty.shown[b.id] === undefined
              ? b
              : {
                  ...b,
                  text: escapeHtml(plain(b.text).slice(0, ty.shown[b.id])),
                }
        }
        number={number}
        readOnly={readOnly || ty.shown[b.id] !== undefined}
        setRef={(el) => refs.current.set(b.id, el)}
        onInput={(html) => {
          typing.release(b.id);
          onInput(b, html);
        }}
        onKey={(e) => onKey(b, index, e)}
        onPasteLines={(lines) => pasteLines(index, lines)}
        onPasteOwn={(data) => pasteOwn(b, data)}
        onPasteFiles={
          takesFiles ? (chosen) => addFiles(chosen, b.id) : undefined
        }
        onRefuseFiles={() => setNoFiles({ after: b.id })}
        patch={(change) => replace(b.id, change)}
        toggle={() => replace(b.id, { checked: !b.checked })}
        placeholder={seen.length === 1 ? t("emptyLine") : t("typeSlash")}
        alwaysHint={seen.length === 1 && b.text === "" && b.type === "p"}
      />
    );
    return (
      <Fragment key={b.id}>
        <div
          data-block={b.id}
          data-picked={pick.ids.includes(b.id) || undefined}
          onDragOver={(e) => drag.over(e, b)}
          onDrop={(e) => drag.drop(e, b)}
          className={cn(
            "group/row relative -mx-1 rounded px-1 touch:pr-12",
            b.writing && "bot-line-in",
            pick.ids.includes(b.id) && "bg-primary/15",
            drag.line?.ids.includes(b.id) && "opacity-40",
            drag.line?.over === b.id &&
              (drag.line.side === "left"
                ? "shadow-[-2px_0_0_0_var(--color-primary)]"
                : drag.line.side === "right"
                  ? "shadow-[2px_0_0_0_var(--color-primary)]"
                  : drag.line.after
                    ? "shadow-[0_2px_0_0_var(--color-primary)]"
                    : "shadow-[0_-2px_0_0_var(--color-primary)]"),
          )}
        >
          {!readOnly && (
            <RowHandles
              b={b}
              menuOpen={menuFor === b.id}
              setMenuOpen={(on) => {
                // The menu is of its own line.
                if (on) pick.clear();
                setMenuFor(on ? b.id : null);
              }}
              backToLine={() => {
                const el = refs.current.get(b.id);
                if (el && document.contains(el)) placeCaret(el, "end");
              }}
              first={places[0] === b}
              last={places.at(-1) === b}
              move={(by) => move(b.id, by)}
              column={columnOf(blocks, b.id)}
              toColumn={(by) => {
                const next = toColumn(blocks, b.id, by);
                if (next) set(next);
                focus(b.id, "end");
              }}
              turn={(type, tick) => {
                replace(b.id, tick ? { checked: !b.checked } : { type });
                focus(b.id, "end");
              }}
              remove={() => removeLines([b.id])}
              onDragStart={(e) => drag.start(b.id, e)}
              top={
                b.type === "h1"
                  ? "mt-7"
                  : b.type === "h2"
                    ? "mt-5"
                    : b.type === "h3"
                      ? "mt-3"
                      : ""
              }
            />
          )}
          {line}
          <AuthorMark by={b.by} />
          {others.get(b.id)?.map((c) => (
            <PersonCursor
              key={c.id}
              name={c.name}
              color={c.color}
              drawn={c.drawn}
              text={b.text}
              at={() => refs.current.get(b.id) ?? null}
            />
          ))}
          {(b.writing || ty.trail[b.id]) && (
            <span
              aria-hidden
              className={cn(
                "pointer-events-none absolute inset-y-0.5 -left-2 w-[3px] rounded bg-violet-500 transition-opacity duration-[600ms]",
                !b.writing && "opacity-40",
                ty.trail[b.id] === "fade" && "opacity-0",
              )}
            />
          )}
          {(ty.cursor === b.id || ty.leaving === b.id) && (
            <BotCursorTag
              who={b.writing ?? b.by}
              n={lineNo}
              at={() => refs.current.get(b.id) ?? null}
              typed={
                cell
                  ? cell.row * 1e6 + cell.col * 1e3 + cell.chars
                  : ty.shown[b.id]
              }
              leaving={ty.leaving === b.id}
              table={b.type === "table"}
            />
          )}
        </div>
        {sendings.filter((s) => s.after === b.id).map(sendingLine)}
        {noFiles?.after === b.id && refusal}
        {written}
      </Fragment>
    );
  });
  // The rows of a group of columns stand side by side, and one under
  // another where the page is narrow.
  const laid = (rows: ReactNode[]) => {
    const out: ReactNode[] = [];
    let at = 0;
    for (const group of groupsOf(blocks)) {
      let from = group.open + 1;
      out.push(
        ...rows.slice(at, from),
        <div key={`columns-${blocks[group.open].id}`} className="@container">
          <div className="flex flex-col gap-y-0.5 @lg:flex-row @lg:gap-x-7">
            {columnsOf(blocks, group).map((lines) => {
              // With the mark after them, where a draft may stand too.
              const own = rows.slice(from, (from += lines.length + 1));
              return lines.some(drawn) ? (
                <div
                  key={lines[0].id}
                  data-column
                  className="flex min-w-0 flex-1 flex-col gap-0.5"
                >
                  {own}
                </div>
              ) : (
                own
              );
            })}
          </div>
        </div>,
      );
      at = group.close + 1;
    }
    out.push(...rows.slice(at));
    return out;
  };
  return (
    <div
      ref={root}
      tabIndex={-1}
      className={cn(
        "flex flex-col gap-0.5 outline-none focus-visible:ring-0",
        pick.pulling && "select-none",
      )}
      onKeyDown={pick.onKey}
      onDragEnd={() => {
        drag.end();
        pick.hold();
      }}
      onDragOver={(e) => {
        drag.overGap(e);
        filesOver(e);
      }}
      onDrop={(e) => {
        drag.dropGap(e);
        dropFiles(e);
      }}
      onBlur={references.close}
    >
      {laid(rows)}
      {pick.ids.length > 0 && (
        <p role="status" className="sr-only">
          {t("linesPicked", { n: pick.ids.length })}
        </p>
      )}
      {sendings
        .filter((s) => !seen.some((b) => b.id === s.after))
        .map(sendingLine)}
      {noFiles && !seen.some((b) => b.id === noFiles.after) && refusal}
      {(tasksUnread || drafts.unread) && taskEnv && (
        <p role="status" className="text-xs text-muted-foreground">
          {taskEnv.t("task.unread")}
        </p>
      )}
      {(link?.begin || (!readOnly && (taskEnv || marks))) && (
        <FormatBubble
          {...marks}
          task={
            taskEnv && drafts.writer
              ? { label: taskEnv.t("task.make"), make: taskOfWords }
              : undefined
          }
          comment={
            comments && link?.begin
              ? { label: comments.t("comment.make"), begin: link.begin }
              : undefined
          }
        />
      )}
      {references.menu}
      {takesFiles && (
        <input
          ref={chooser}
          type="file"
          multiple
          hidden
          onChange={(e) => {
            const chosen = [...(e.target.files ?? [])];
            // The same one may be chosen again.
            e.target.value = "";
            addFiles(chosen, chooseFor.current);
          }}
        />
      )}
      {slash && (
        <SlashMenu
          omit={omit}
          files={takesFiles}
          inColumn={!!columnOf(blocks, slash.blockId)}
          extras={extras}
          query={slash.query}
          rect={slash.rect}
          chosen={slash.chosen}
          bot={bot}
          task={drafts.writer && taskEnv?.t("task.new")}
          t={t}
          choose={runSlash}
          close={() => setSlash(null)}
        />
      )}
    </div>
  );
}
