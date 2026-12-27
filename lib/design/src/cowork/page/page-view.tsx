import { EyeIcon } from "lucide-react";
import { CollectionContext } from "../blocks/block-line";
import { TitleContext } from "../blocks/use-drag";
import { pageTitle } from "../tree/title";
import {
  type DragEvent,
  type ReactNode,
  type RefObject,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { cn } from "../../lib/class-names";
import { type PageDoor, usePageComments } from "../comments/use-page-comments";
import { holdFocus } from "../editor/caret";
import { collectionOf } from "../editor/columns";
import { Editable } from "../editor/editable";
import { VIEWS } from "../editor/keys";
import { listed } from "../collection/listed";
import { reveal } from "../env/design";
import { ago, Face, useDesign, useEnv, useName, useT } from "../env/env";
import { AddProp } from "../props/add-prop";
import { hasValue } from "../props/kinds";
import { PropName } from "../props/prop-name";
import { PropValue } from "../props/prop-value";
import { ValueText } from "../props/value-text";
import { ShareDialog } from "../share/share-dialog";
import { shareSummary } from "../share/summary";
import type {
  Block,
  Grant,
  Kind,
  Managers,
  Page,
  PropDef,
  Role,
  Value,
  Version,
  ViewType,
} from "../port/model";
import type { Keeping } from "../port/port";
import {
  ancestors,
  canEdit,
  childrenOf,
  grantsOf,
  narrowedAbove,
  type Pages,
} from "../tree/tree";
import {
  BUILTIN_TEMPLATES,
  type BuiltinTemplate,
  templateLines,
} from "./builtin-templates";
import { droppedFiles, sendToFolder } from "../files/folder-uploads";
import { ToolsSlot } from "../folder/tools";
import { useKeeps } from "../files/use-keeps";
import { type SaveState, PageHeader } from "./header";
import { LeftWords } from "../window/left-words";
import { MarkdownView } from "./markdown-view";
import { type MoreItem, moreItems } from "./more";
import { sameLines } from "./rebase";
import { useWide, type WideStore } from "./use-wide";
import { ReplaceTemplateDialog } from "./replace-template-dialog";
import { type TemplateCard, Templates } from "./templates";
import { NotSaved } from "./use-page";

// What a page's screen does to the data around it: each call is one
// change the app keeps through its port.
export interface PageActions {
  go: (id: string) => void;
  setTitle: (title: string) => void;
  setBlocks: (blocks: Block[]) => void;
  // Shows the pages inside another way to this person alone.
  showView: (view: ViewType) => void;
  setValue: (prop: string, value: Value) => void;
  // Hands the page to a bot, which then writes in it.
  handTo: (bot: string) => void;
  addOption: (prop: string, name: string) => string | Promise<string>;
  // Defines one on the parent, or on the page itself where it has none.
  // Absent where the app defines none from a page. One that could not be
  // defined is answered false.
  addProp?: (name: string, kind: Kind) => void | Promise<boolean>;
  renameProp: (prop: string, name: string) => void;
  removeProp: (prop: string) => void;
  // Takes the page to the trash and says so, with the way back.
  trash: () => void;
  // Absent where this page has no copy, as a file's page.
  duplicate?: () => void;
  // Absent where the app keeps no templates.
  saveTemplate?: () => void;
  // Saving makes a template of its own and writes over none, so nothing
  // is asked first (ADR-0436).
  copiesTemplate?: boolean;
  // Makes a template to be written from nothing. Absent where the app
  // makes none.
  newTemplate?: () => void;
  applyTemplate: (id: string) => void;
  // What starting from a built-in template writes. Absent where the
  // page takes no lines: none is offered there.
  starts?: {
    // The title and the lines, as one change, made from the page as it
    // is when written, which may not be drawn yet.
    write: (make: (now: Page) => { title?: string; blocks?: Block[] }) => void;
    // Makes the page show the pages inside it, opening as `layout`, once
    // what was written is kept, and then writes what `make` answers of
    // the page as it then is, though the person has left it. Answers what
    // puts its views back, unless they were changed again since. Rejects,
    // writing nothing, where they could not be changed: with NotSaved
    // where what was written is not kept, else with why, in the person's
    // words.
    gather: (
      make: (now: Page) => { title?: string; blocks?: Block[] },
      layout: "table" | "board",
    ) => Promise<() => void>;
    // Makes the page a folder, as `gather` makes it show its pages.
    // Absent where this page cannot be one.
    folder?: (
      make: (now: Page) => { title?: string; blocks?: Block[] },
    ) => Promise<() => void>;
  };
  setShare: (grants: Grant[] | undefined, restricted?: boolean) => void;
  // Absent where the app has no role for the organization at large, or
  // no link anyone may open: Share then leaves the line out.
  setOrgRole?: (role: Role) => void;
  setPublicLink?: (on: boolean) => void;
  retrySave: () => void;
  resolveSave: (keep: "mine" | "theirs") => void;
  toggleChat: () => void;
}

// A built-in template as it was applied, for Ctrl+Z to take back.
interface Started {
  page: string;
  before: { title: string; blocks: Block[] };
  after: { title: string; blocks: Block[] };
  putBack?: () => void;
  // How the page showed the pages inside once the template was applied.
  shown?: string;
  // The page has come to say what was written.
  matched?: boolean;
}

// Out of sight until the head of the page is pointed at or holds the
// focus, and always in sight with a finger.
const QUIET =
  "pointer:opacity-0 pointer:group-hover/head:opacity-100 pointer:focus-within:opacity-100";

// One page, written where it is read. Its header keeps the few things
// that have no place in the text, always in sight: who changed it and
// when, whether it is saved, who else is here, Share, and one ⋯. The
// lines and the pages inside are drawn by the app's own parts, given as
// `body` and `inside`.
export function PageView({
  page,
  pages,
  sheet,
  role,
  orgDefault,
  owner,
  managers,
  restrictionUnread,
  save,
  kept,
  unplaced,
  here,
  chats,
  chatOpen,
  preview,
  openHistory,
  closePreview,
  templates,
  titleRef,
  actions,
  body,
  inside,
  footer,
  moreExtra,
  shareExtra = [],
  widths,
  textless,
  restrictable,
  shareable = true,
  shareNote,
  sharesUnread,
  comments: door,
  notice,
}: {
  page: Page;
  // What the app says above the page's title.
  notice?: ReactNode;
  // Every page the screen holds: the path above this one, its pages
  // below and the grants it goes by are read from them.
  pages: Pages;
  // The properties this page may have of its parent's, which are listed
  // before the page's own: the ones with a value are listed, the others
  // offered to add.
  sheet: PropDef[];
  role: Role | null;
  // Absent where the app has no organization to share with.
  orgDefault?: Role;
  owner: string;
  // Who manages the page; see ShareDialog.
  managers?: { read: () => Promise<Managers | null>; of: unknown };
  restrictionUnread?: boolean;
  save: SaveState;
  // Of an app that keeps unsaved writing: what usePage answers as
  // `kept` and `unplaced`.
  kept?: Keeping | null;
  unplaced?: { title?: string; lines?: string[]; discard: () => void }[];
  // Who else has the page open now, bots writing in it included.
  here: string[];
  // How many lines its conversation holds.
  chats: number;
  chatOpen: boolean;
  // The version picked in the history: the page behind it shows that
  // version, read-only, while it is picked.
  preview: Version | null;
  // Absent where the app keeps no history.
  // It is given what puts the focus back where the history was opened
  // from, for when the history closes.
  openHistory?: (restoreFocus: () => void) => void;
  closePreview: () => void;
  // The templates the page above keeps, which saving one there writes
  // over. Absent where the app keeps no templates.
  templates?: TemplateCard[];
  titleRef: RefObject<HTMLDivElement | null>;
  actions: PageActions;
  // The page's lines, as the page (or the version) shows them.
  body: (blocks: Block[], readOnly: boolean) => ReactNode;
  // The pages inside, shown below the text where there are any.
  inside: (readOnly: boolean) => ReactNode;
  // What the app shows below the lines: comments, say.
  footer?: ReactNode;
  // Items the app adds to the ⋯: the favourite, with the id "pin", and
  // what a person who cannot write the page has no other way to. With
  // the trash it stays within MORE_LIMIT.
  moreExtra?: MoreItem[];
  // Items the app adds to the Share dialog, such as an export. A page
  // that is not shared holds them in the ⋯.
  shareExtra?: MoreItem[];
  // Where the app keeps which pages are read wide. Absent, the ⋯ offers
  // no wide view.
  widths?: WideStore;
  // True where the page has no lines, so no Markdown of them.
  textless?: boolean;
  // False where the app cannot narrow who a page reaches.
  restrictable?: boolean;
  // False where this kind of page is shared with nobody.
  shareable?: boolean;
  // What the app says sharing does, in the Share dialog.
  shareNote?: string;
  // Present where the page's grants could not be read; see ShareDialog.
  sharesUnread?: () => void;
  // What the page's comments ask of it (usePage answers `saved` and
  // `reread`), where the app has comments: the bubble at the top then
  // opens them, in place of a conversation of the app's own.
  comments?: PageDoor;
}) {
  const { t } = useT();
  const env = useEnv();
  const { viewer, teams } = env;
  const design = useDesign();
  const name = useName();
  const [sharing, setSharing] = useState(false);
  const [markdown, setMarkdown] = useState(false);
  // The page whose saving as a template waits for a yes.
  const [replacing, setReplacing] = useState<string>();
  // Who manages a page, as the share window last read it.
  const [reached, setReached] = useState<{
    page: string;
    who: string[] | null;
  }>();
  // The properties without a value that this person took up on the page
  // open, kept in sight until they leave it.
  const [taken, setTaken] = useState<{
    page: string;
    props: string[];
    // One that arrived by itself, whose row takes the focus.
    focus?: string;
  }>();
  const takenHere = taken?.page === page.id ? taken.props : [];
  const take = (prop: string) =>
    setTaken({ page: page.id, props: [...takenHere, prop] });
  // The property just added, whose row takes the focus.
  const added = useRef<string | null>(null);
  useEffect(() => {
    const prop = added.current ?? taken?.focus;
    if (!prop) return;
    document
      .querySelector<HTMLElement>(`[data-prop="${prop}"] button`)
      ?.focus();
    added.current = null;
  }, [taken]);
  // The definition asked for, whose row is shown once the page has it.
  const [wanted, setWanted] = useState<{
    page: string;
    known: string[];
    name: string;
    // Whether its row takes the focus.
    focus: boolean;
  }>();
  // What a person does next is theirs: the row asked for no longer takes
  // the focus from it.
  useEffect(() => {
    if (!wanted?.focus) return;
    const drop = () => setWanted((w) => w && { ...w, focus: false });
    const on = ["pointerdown", "keydown"] as const;
    on.forEach((type) => document.addEventListener(type, drop, true));
    return () =>
      on.forEach((type) => document.removeEventListener(type, drop, true));
  }, [wanted]);
  // A window that closes gives the focus back to where it was opened
  // from: the ⋯ for its menu, the Share button for sharing.
  const shareButton = useRef<HTMLButtonElement>(null);
  const readOnly = !canEdit(role) || preview !== null;
  const comments = usePageComments({
    page,
    pages,
    role,
    current: preview === null,
    saved: save === "saved",
    door,
    go: actions.go,
  });
  const children = childrenOf(pages, page.id);
  // A folder always shows what it holds, though that be nothing.
  const gathers =
    !!page.folder ||
    listed(children, page.blocks).length > 0 ||
    page.collection;
  // A line of the body places them; without one they stay below it.
  const placed = collectionOf(preview ? preview.blocks : page.blocks);
  const below = gathers && !placed;
  // A page with an assignee is a task, whose status shows whatever it is.
  const isTask = hasValue(page.values.assignee);
  // The parent's definition holds where the page's own has its ID.
  const defined = [
    ...sheet,
    ...(page.own ?? []).filter(
      (d) => !sheet.some((above) => above.id === d.id),
    ),
  ];
  const shownProps = defined.filter(
    (d) =>
      hasValue(page.values[d.id]) ||
      (isTask && d.kind === "status") ||
      (!readOnly && takenHere.includes(d.id)),
  );
  const unset = defined.filter(
    (d) => !shownProps.includes(d) && d.kind !== "unknown",
  );
  const mayAdd = !readOnly && (!!actions.addProp || unset.length > 0);
  const defines =
    actions.addProp &&
    ((name: string, kind: Kind, away?: boolean) => {
      const known = defined.map((d) => d.id);
      setWanted({ page: page.id, known, name, focus: !away });
      void Promise.resolve(actions.addProp?.(name, kind)).then(
        (done) => done === false && setWanted(undefined),
      );
    });
  const arrived =
    wanted?.page === page.id
      ? defined.find(
          (d) => d.name === wanted.name && !wanted.known.includes(d.id),
        )?.id
      : undefined;
  if (arrived) {
    setWanted(undefined);
    setTaken({
      page: page.id,
      props: [...takenHere, arrived],
      focus: wanted?.focus ? arrived : undefined,
    });
  }
  const seen = page.blocks.filter((b) => b.type !== "hidden");
  const blank =
    seen.length === 1 &&
    seen[0].type === "p" &&
    seen[0].text === "" &&
    !gathers;
  // A folder without words offers to write some, and shows a reader
  // none (ADR-0388 decision 5).
  const [writing, setWriting] = useState<string>();
  const keeps = useKeeps(env.files);
  const offersWords =
    !!page.folder &&
    !preview &&
    writing !== page.id &&
    seen.length === 1 &&
    seen[0].type === "p" &&
    seen[0].text === "";
  // Files let go anywhere on a folder become its pages, whatever line
  // they land on: caught before the lines are asked. Where they are not
  // taken they are held all the same, or the browser opens them.
  const takesDrop = !!page.folder && !readOnly && !!env.files && keeps;
  const [noDirectory, setNoDirectory] = useState<string>();
  // Where a folder's buttons stand, beside its title.
  const [tools, setTools] = useState<HTMLDivElement | null>(null);
  const dragged = (e: DragEvent) =>
    !!page.folder && e.dataTransfer.types.includes("Files");
  const access = grantsOf(pages, page);
  const visitors = here.filter(
    (who, i, all) => who !== viewer && all.indexOf(who) === i,
  );

  // Whom a reader asks for more: a manager the page names, or else the
  // space's owner.
  const manager = access.grants.find((g) => g.role === "manage")?.who;
  const askWho = manager && manager !== viewer ? name(manager) : name(owner);

  function showHistory() {
    openHistory?.(
      holdFocus(() => document.querySelector<HTMLElement>("[data-page-more]")),
    );
  }
  const { wide, toggle: toggleWide } = useWide(page.id, widths);
  // The body as text, and what else the app sends a page out as: the
  // Share dialog holds them, and the ⋯ where the page has none.
  const sent: MoreItem[] = textless
    ? shareExtra
    : [
        {
          id: "markdown",
          label: t("asMarkdown"),
          key: "m",
          run: () => setMarkdown(true),
        },
        ...shareExtra,
      ];
  const own = moreItems(
    t,
    readOnly,
    {
      wide: toggleWide && { on: wide, toggle: toggleWide },
      history: openHistory && showHistory,
      saveTemplate:
        actions.saveTemplate &&
        (() =>
          !actions.copiesTemplate && templates?.length
            ? setReplacing(page.id)
            : actions.saveTemplate?.()),
    },
    moreExtra,
  );
  const more = shareable ? own : [...own, ...sent];
  // A copy is made from the page's row in the tree; its keys still work
  // on the open page.
  const duplicate = !readOnly && actions.duplicate;
  const keyed: MoreItem[] = [
    ...own,
    ...sent,
    ...(duplicate
      ? [{ id: "duplicate", label: "", key: "d", run: duplicate }]
      : []),
  ];
  // Held until anything written after the template shows: from then on
  // undo is the browser's, even where the page comes to say the same
  // again. A view or a property changed since lets go of it too, so it
  // is never put back over.
  const [started, setStarted] = useState<Started>();
  const shown = JSON.stringify([page.view, page.sheet]);
  const held = started?.page === page.id ? started : undefined;
  const asWritten =
    !!held &&
    page.title === held.after.title &&
    sameLines(page.blocks, held.after.blocks);
  if (held && held.shown !== shown) {
    setStarted(held.shown === undefined ? { ...held, shown } : undefined);
  } else if (held && !readOnly && asWritten !== !!held.matched) {
    setStarted(asWritten ? { ...held, matched: true } : undefined);
  }
  const unstarted =
    held &&
    held.shown === shown &&
    !readOnly &&
    children.length === 0 &&
    asWritten
      ? held
      : undefined;
  // The page a view is being written for.
  const applying = useRef<string | null>(null);
  const [refused, setRefused] = useState<{ page: string; why: string }>();
  const start = async (template: BuiltinTemplate) => {
    const starts = actions.starts;
    if (!starts || applying.current === page.id) return;
    setRefused(undefined);
    // What the page said as the template was written over it.
    let written: Pick<Started, "before" | "after"> | undefined;
    const make = (now: Page) => {
      const untouched = now.blocks.every(
        (b) => b.type === "hidden" || (b.type === "p" && b.text === ""),
      );
      const lines = templateLines(template, t, viewer);
      const change = {
        ...(!now.title.trim() && { title: t(template.name) }),
        // Lines written since the template was picked stay, below.
        ...(lines.length > 0 && {
          blocks: untouched ? lines : [...lines, ...now.blocks],
        }),
      };
      const before = { title: now.title, blocks: now.blocks };
      written = { before, after: { ...before, ...change } };
      return change;
    };
    let putBack: (() => void) | undefined;
    const makes = template.makes;
    if (!makes) starts.write(make);
    else {
      // The view goes first: where it cannot be written nothing is, and
      // the templates stay to be picked again.
      applying.current = page.id;
      try {
        putBack =
          makes === "folder"
            ? await starts.folder?.(make)
            : await starts.gather(make, makes);
      } catch (error) {
        const why =
          error instanceof NotSaved
            ? t("templateUnsaved")
            : error instanceof Error
              ? error.message
              : String(error);
        setRefused({ page: page.id, why });
        return;
      } finally {
        applying.current = null;
      }
    }
    if (written) setStarted({ page: page.id, ...written, putBack });
  };
  const takeBack =
    unstarted &&
    (() => {
      const { before, after, putBack } = unstarted;
      setStarted(undefined);
      if (
        after.title !== before.title ||
        !sameLines(after.blocks, before.blocks)
      )
        actions.starts?.write(() => before);
      putBack?.();
    });

  const latestMore = useRef(keyed);
  const latestTakeBack = useRef(takeBack);
  useLayoutEffect(() => {
    latestMore.current = keyed;
    latestTakeBack.current = takeBack;
  });
  const { showView } = actions;
  useEffect(() => {
    const keys = (e: KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey) || e.shiftKey) return;
      if (e.isComposing) return;
      if (!e.altKey) {
        const at = e.target as Element;
        const here = at === document.body || at.closest?.("[data-page-area]");
        if (e.code !== "KeyZ" || !here || !latestTakeBack.current) return;
        e.preventDefault();
        latestTakeBack.current();
        return;
      }
      // Ctrl+Alt+1 to 4 shows the pages inside as a list, a table, a
      // board or a calendar.
      const digit = /^Digit([1-4])$/.exec(e.code)?.[1];
      if (digit) {
        e.preventDefault();
        showView(VIEWS[Number(digit) - 1]);
        return;
      }
      const letter = /^Key([A-Z])$/.exec(e.code)?.[1]?.toLowerCase();
      const item = letter && latestMore.current.find((m) => m.key === letter);
      if (!item) return;
      e.preventDefault();
      item.run();
    };
    addEventListener("keydown", keys);
    return () => removeEventListener("keydown", keys);
  }, [showView]);

  // After a page goes to the trash the focus goes to the next row of
  // the tree, or the one above it, not to the top of the screen.
  const afterTrash = useRef<string | null>(null);
  const trash = () => {
    const siblings = childrenOf(pages, page.parent);
    const at = siblings.findIndex((x) => x.id === page.id);
    afterTrash.current =
      (siblings[at + 1] ?? siblings[at - 1])?.id ?? page.parent;
    actions.trash();
    const row = afterTrash.current;
    // The menu that held the command gives its focus back after the
    // page has gone, so the row is claimed again until the focus stays.
    const claim = () => {
      const el =
        document.querySelector<HTMLElement>(`[data-tree-row="${row}"]`) ??
        document.querySelector<HTMLElement>("[data-tree-row]");
      const now = document.activeElement;
      if (el && (!now || now === document.body || !el.contains(now)))
        if (!now?.closest?.("[data-tree-row]")) el.focus();
    };
    for (const ms of [0, 60, 200, 450]) setTimeout(claim, ms);
  };

  const lines = !offersWords ? (
    <TitleContext.Provider
      value={
        actions.starts && !page.reserved
          ? {
              ref: titleRef,
              write: (words) => actions.starts?.write(() => words),
            }
          : undefined
      }
    >
      <CollectionContext.Provider value={placed ? inside(readOnly) : null}>
        {body(preview ? preview.blocks : page.blocks, readOnly)}
      </CollectionContext.Provider>
    </TitleContext.Provider>
  ) : null;
  // A folder stands as its title and what it holds: who changed it and
  // the offer to write about it come to a pointer or the focus and take
  // no line of their own. A reader's line stays, for it says they read.
  const quiet = !!page.folder && !readOnly;
  const writeAbout = (
    <button
      type="button"
      onClick={() => {
        setWriting(page.id);
        requestAnimationFrame(() =>
          document
            .querySelector<HTMLElement>(
              "article [role=textbox][aria-multiline=true]",
            )
            ?.focus(),
        );
      }}
      className="flex h-8 items-center rounded px-1.5 text-sm text-muted-foreground hover:bg-muted touch:h-11"
    >
      {t("folder.writeAbout")}
    </button>
  );
  const meta = (
    <>
      {/* Who changed it last opens what changed: the versions. */}
      <button
        type="button"
        onClick={showHistory}
        disabled={!openHistory}
        title={t("history")}
        className="-mx-1 inline-flex h-8 items-center gap-1.5 rounded px-1 hover:bg-muted hover:text-foreground touch:h-11"
      >
        <Face id={page.by} size={16} />
        {t("editedBy", { who: name(page.by), when: ago(t, page.at) })}
      </button>
      {readOnly && (
        <span className="inline-flex items-center gap-1 rounded bg-muted px-1.5 py-px text-xs text-foreground/80">
          <EyeIcon className="size-3.5" />
          {t("readOnly", {
            role: role ? t(`role.${role}`) : t("role.none"),
          })}
        </span>
      )}
      {readOnly && askWho && (
        <span className="block pt-1 text-xs text-muted-foreground">
          {t("readOnlyWhy", { who: askWho })}
        </span>
      )}
      {/* Faint until the top of the page is pointed at or holds the
              focus, and always in sight with a finger. */}
      {mayAdd && (
        <AddProp
          unset={unset}
          take={(prop) => {
            added.current = prop;
            take(prop);
          }}
          add={defines}
          className={reveal(design, "head")}
        />
      )}
    </>
  );
  const builtins: TemplateCard[] = actions.starts
    ? BUILTIN_TEMPLATES.filter(
        (b) => b.makes !== "folder" || actions.starts?.folder,
      ).map((b) => ({
        id: b.id,
        name: t(b.name),
        about: t(b.about),
        lines: b.lines.map(([type]) => type),
        makes: b.makes,
        further: b.id === "builtin:todo",
      }))
    : [];
  const startable =
    blank &&
    !readOnly &&
    !unstarted &&
    (builtins.length + (templates?.length ?? 0) > 0 || !!actions.newTemplate);
  // A page opened blank keeps the width its cards stand in until it is
  // left, so that the first letter typed moves nothing.
  const [fresh, setFresh] = useState<string>();
  if (startable && fresh !== page.id) setFresh(page.id);
  const roomy = fresh === page.id && !wide && !page.folder;
  return (
    <div
      data-page-area
      className="group/page flex min-h-full flex-col"
      onDragOverCapture={(e) => {
        if (!dragged(e)) return;
        e.preventDefault();
        e.stopPropagation();
        e.dataTransfer.dropEffect = takesDrop ? "copy" : "none";
      }}
      onDropCapture={(e) => {
        if (!dragged(e)) return;
        e.preventDefault();
        e.stopPropagation();
        if (!takesDrop) return;
        const dropped = droppedFiles(e.dataTransfer);
        setNoDirectory(dropped.directory ? page.id : undefined);
        sendToFolder(env, page.id, dropped.files);
      }}
    >
      <PageHeader
        page={page}
        trail={ancestors(pages, page)}
        here={visitors}
        save={save}
        kept={kept}
        retrySave={actions.retrySave}
        resolveSave={actions.resolveSave}
        chats={comments ? comments.open : chats}
        chatOpen={comments ? comments.listOpen : chatOpen}
        toggleChat={comments ? comments.toggleList : actions.toggleChat}
        chatLabel={comments?.label}
        chatButton={comments?.bubbleRef}
        // Unread grants or narrowing say nothing of whom the page reaches.
        shareLabel={
          sharesUnread || restrictionUnread
            ? ""
            : shareSummary(t, access, {
                above: !!narrowedAbove(pages, page),
                managers: reached?.page === page.id ? reached.who : undefined,
                teams,
              })
        }
        openShare={shareable ? () => setSharing(true) : undefined}
        shareButton={shareButton}
        more={more}
        canTrash={!readOnly && !page.reserved}
        trash={trash}
        onCloseMenu={(e) => {
          // Not back to the ⋯ of a page that is gone.
          if (afterTrash.current) {
            e.preventDefault();
            afterTrash.current = null;
          }
        }}
        go={actions.go}
      />

      <article
        className={cn(
          // 40.5rem less the margins is the 35rem measure. A page that
          // holds others keeps its text on the same left line as the
          // pages below it, not centred above them.
          "w-full px-6 pt-12 pointer:pl-16",
          wide ? "max-w-none" : "max-w-[40.5rem]",
          // What an app says above the title stands 45rem wide, with
          // the page under it on the same left line.
          !!notice && !wide && "max-w-202",
          roomy && "max-w-250 px-10 pt-10 pointer:pl-10",
          // A folder's cards take the width, and its buttons the end of
          // the title's line.
          !!page.folder && "max-w-none px-10 pt-7 pointer:pl-10",
          below ? "mx-0 pb-0" : "mx-auto flex-1 pb-40",
        )}
      >
        {notice}
        {unplaced?.map((u, i) => (
          <div key={i} className="mb-4">
            <LeftWords
              text={[u.title, ...(u.lines ?? [])]
                .filter((x) => x !== undefined)
                .join("\n")}
              label={t("draft.left")}
              copy={t("draft.copy")}
              discard={t("draft.discard")}
              drop={u.discard}
            />
          </div>
        ))}
        {preview && (
          <p
            role="status"
            className="-mt-6 mb-4 flex min-h-8 items-center gap-2 rounded bg-muted px-3 text-sm touch:min-h-11"
          >
            <span className="min-w-0 flex-1 truncate">
              {t("viewing", { when: ago(t, preview.at) })}
            </span>
            <button
              type="button"
              onClick={closePreview}
              className="inline-flex min-h-8 items-center rounded px-2 font-medium underline underline-offset-2 hover:bg-background touch:min-h-11"
            >
              {t("backToNow")}
            </button>
          </p>
        )}
        <div className="group/head relative">
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            <div
              // Narrower than this beside a folder's buttons, they go under.
              className={cn("min-w-0 flex-1", !!page.folder && "min-w-40")}
            >
              <Editable
                plain
                ref={titleRef}
                readOnly={readOnly || !!page.reserved}
                html={
                  page.reserved
                    ? t("skills")
                    : preview
                      ? preview.title
                      : page.title
                }
                label={t("title")}
                placeholder={t(page.folder ? "untitledFolder" : "untitled")}
                onChange={actions.setTitle}
                onKeyDown={(e) => {
                  if (e.nativeEvent.isComposing || e.keyCode === 229) return;
                  if (e.key === "Enter" || e.key === "ArrowDown") {
                    e.preventDefault();
                    const first = document.querySelector<HTMLElement>(
                      "article [role=textbox][aria-multiline=true]",
                    );
                    first?.focus();
                  }
                }}
                className={cn(
                  page.folder ? "screen-title" : "page-title",
                  "data-[empty=true]:before:content-[attr(data-placeholder)]",
                )}
              />
            </div>
            {quiet && (
              <div
                className={cn(
                  "flex items-center gap-2 text-sm text-muted-foreground",
                  QUIET,
                )}
              >
                {meta}
                {offersWords && writeAbout}
              </div>
            )}
            {!!page.folder && <div ref={setTools} />}
          </div>
          {!quiet && (
            <div
              className={cn(
                "mt-2 flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-muted-foreground",
                // On a page opened blank the line comes to a pointer or
                // the focus and takes no room, so the writing stands
                // under the title.
                roomy &&
                  cn(
                    QUIET,
                    "pointer:absolute pointer:inset-x-0 pointer:top-full pointer:-mt-1",
                  ),
              )}
            >
              {meta}
            </div>
          )}

          {shownProps.length > 0 && (
            <dl className="mt-5 grid w-full grid-cols-[9rem_1fr] items-center gap-x-2 gap-y-0.5">
              {shownProps.map((d) => (
                <div key={d.id} className="contents">
                  <dt>
                    {readOnly ? (
                      <span className="px-1.5 text-sm text-muted-foreground">
                        {d.name}
                      </span>
                    ) : (
                      <PropName
                        def={d}
                        rename={(n) => actions.renameProp(d.id, n)}
                        remove={() => actions.removeProp(d.id)}
                      />
                    )}
                  </dt>
                  <dd data-prop={d.id}>
                    {readOnly ? (
                      <span className="px-1.5 text-sm">
                        <ValueText def={d} value={page.values[d.id] ?? null} />
                      </span>
                    ) : (
                      <PropValue
                        def={d}
                        page={page}
                        empty={t("empty")}
                        set={(v) => {
                          // A row emptied stays, for another value.
                          if (!hasValue(v) && !takenHere.includes(d.id))
                            take(d.id);
                          actions.setValue(d.id, v);
                        }}
                        addOption={(n) => actions.addOption(d.id, n)}
                        handTo={actions.handTo}
                      />
                    )}
                  </dd>
                </div>
              ))}
            </dl>
          )}
        </div>

        <div className={page.folder ? (offersWords ? "mt-5" : "mt-2") : "mt-6"}>
          {comments ? comments.over(lines) : lines}
        </div>
        {footer}
        {noDirectory === page.id && (
          <p role="status" className="py-1 text-sm text-muted-foreground">
            {t("folder.noDirectories")}
          </p>
        )}

        {startable && (
          <Templates
            key={page.id}
            own={templates ?? []}
            builtins={builtins}
            create={actions.newTemplate}
            failed={refused?.page === page.id ? refused.why : undefined}
            apply={(id) => {
              const builtin = BUILTIN_TEMPLATES.find((b) => b.id === id);
              if (builtin) void start(builtin);
              else actions.applyTemplate(id);
            }}
          />
        )}
      </article>

      {/* The pages inside take the whole width beside the column, 24
          pixels from each edge: a board shows its five columns at 1440
          pixels. The 35rem measure stays with the text above. */}
      {below && (
        <section
          className={cn(
            "w-full px-6 pb-40 pointer:pl-16",
            !!page.folder && "px-10 pointer:pl-10",
          )}
        >
          <ToolsSlot.Provider value={tools}>
            {inside(readOnly)}
          </ToolsSlot.Provider>
        </section>
      )}

      {comments?.window}
      <ReplaceTemplateDialog
        name={replacing === page.id ? (templates?.[0]?.name ?? null) : null}
        keep={() => setReplacing(undefined)}
        replace={() => {
          setReplacing(undefined);
          actions.saveTemplate?.();
        }}
      />
      <ShareDialog
        page={page}
        pages={pages}
        orgDefault={orgDefault}
        owner={owner}
        managers={managers}
        told={(of, who) => setReached({ page: of, who })}
        restrictionUnread={restrictionUnread}
        open={sharing}
        close={() => setSharing(false)}
        closed={() => shareButton.current?.focus()}
        role={role}
        setShare={actions.setShare}
        setOrgRole={actions.setOrgRole}
        setPublicLink={actions.setPublicLink}
        restrictable={restrictable}
        note={shareNote}
        unread={sharesUnread}
        extra={sent}
      />
      <MarkdownView
        blocks={page.blocks}
        titleOf={(id) => pageTitle(pages[id], t)}
        open={markdown}
        close={() => setMarkdown(false)}
        readOnly={readOnly}
        apply={actions.setBlocks}
      />
    </div>
  );
}
