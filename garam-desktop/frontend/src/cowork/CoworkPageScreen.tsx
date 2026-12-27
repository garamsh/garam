import { Blocks, type BlocksActions } from "@garam/design/cowork/blocks/blocks";
import { Collection } from "@garam/design/cowork/collection/collection";
import type { CollectionActions } from "@garam/design/cowork/collection/actions";
import { useShownSort } from "@garam/design/cowork/collection/use-shown-sort";
import { moveTargets, holdsFolder } from "@garam/design/cowork/tree/tree";
import { useShownView } from "@garam/design/cowork/collection/use-shown-view";
import { useName } from "@garam/design/cowork/env/env";
import { FilePage } from "@garam/design/cowork/files/file-page";
import { History } from "@garam/design/cowork/history/history";
import { useVersions } from "@garam/design/cowork/history/use-versions";
import { fromMarkdown } from "@garam/design/cowork/editor/markdown";
import { LeaveDialog } from "@garam/design/cowork/page/leave-dialog";
import type { MoreItem } from "@garam/design/cowork/page/more";
import {
  PageView,
  type PageActions,
} from "@garam/design/cowork/page/page-view";
import { useReturnable } from "../menu/places";
import { nothingIn } from "./nothingIn";
import { useSavedTemplates } from "./useSavedTemplates";
import { NotSaved, usePage } from "@garam/design/cowork/page/use-page";
import type {
  Kind,
  Page,
  PropDef,
  Value,
  Version,
  ViewType,
} from "@garam/design/cowork/port/model";
import { canEdit, childrenOf } from "@garam/design/cowork/tree/tree";
import type { SlashExtra } from "@garam/design/cowork/editor/slash-menu";
import { BotIcon } from "lucide-react";
import {
  type ReactNode,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";

import type { CanvasImages } from "./canvasImages";
import { CommentRecovery } from "./CommentRecovery";
import type { UnreadComments } from "../core/comments";
import {
  type CoworkNode,
  type CoworkSpace,
  NodeType,
  type PageSharing,
  type Person,
  type Sheet,
} from "../core/coworkCore";
import { AskDialog } from "./CoworkAsk";
import { CanvasBody } from "./CoworkDesk";
import { ItemFields } from "./CoworkItem";
import { BUILTINS, isBuiltin, type Port, propDefs } from "./coworkPort";
import { Backlinks } from "./CoworkReferences";
import { CoworkRoom } from "./CoworkRoom";
import { duplicatePage } from "./duplicatePage";
import {
  askable,
  CopyUsage,
  ExportDialog,
  PublishDialog,
  shareable,
} from "./CoworkShare";
import { useT } from "../i18n";
import { codeOf, message } from "../lib/message";
import { useRead } from "../lib/useRead";

// One page, drawn by the shared screens (ADR-0370) with the desktop's
// own parts below it: a schedule's or a to-do's fields, the pages that
// link it and what a bot is asked about it.

export interface PageScreenProps {
  cowork: CoworkSpace;
  port: Port;
  id: string;
  // Every page outside the trash, without lines.
  pages: Record<string, Page>;
  owner: string;
  people: Person[];
  // The space's nodes, which the rooms and the references read.
  nodes: CoworkNode[];
  pinned: boolean;
  pin: (on: boolean) => void;
  go: (id: string | null) => void;
  // Takes the way the open page is left, which holds an edit that is not
  // kept yet; going elsewhere goes through it.
  guard: (leave: ((go: () => void) => unknown) | undefined) => void;
  // Reads the tree and the nodes again after a write.
  changed: () => void;
  // Says that the page went to the trash, with the way back.
  trashed: (id: string, title: string) => void;
  pickPage: (
    done: (picked: string | { title: string }) => void,
    narrow?: { allow?: (page: Page) => boolean; top?: () => void },
  ) => void;
  // Puts a page under another, or at the top, and says what that
  // changed.
  move: (id: string, parent: string | null) => void;
  // Puts the page's sharing where the screens' Share reads who may be
  // added.
  shared: (sharing: PageSharing | undefined) => void;
  canvasImages?: (id: string) => CanvasImages;
  // What stands above the page's title, as a skill's line.
  notice?: ReactNode;
  // A comment to open the page at; another object opens it again.
  openAt?: { comment: string };
  // What the page's list of comments left out.
  unread?: UnreadComments;
  // The lines the space adds to the / menu.
  extras: SlashExtra[];
  // True for a page just made, whose title takes the focus once drawn.
  focusTitle: boolean;
  titleFocused: () => void;
  // Offers the palette the way to show this page's pages another way,
  // while the person may change the page.
  offerViews?: OfferViews;
  // Opens the palette narrowed to the pages below one.
  find: (id: string) => void;
  // Says that the page is there no more, or is not the person's to read.
  gone?: () => void;
}

export type OfferViews = (show?: (view: ViewType) => void) => void;

// Where a page stands among its siblings after a move before `before`,
// last where null: the sibling it follows.
export function follows(
  pages: Record<string, Page>,
  parent: string | null,
  id: string,
  before: string | null,
): string {
  const row = childrenOf(pages, parent).filter((p) => p.id !== id);
  const at = before ? row.findIndex((p) => p.id === before) : row.length;
  return row[(at < 0 ? row.length : at) - 1]?.id ?? "";
}

// The rows of a list drawn at once (ADR-0388 decision 7).
const ROWS = 200;

// The words of a line without its marks, for a card.
const plain = (html: string) =>
  new DOMParser().parseFromString(html, "text/html").body.textContent ?? "";

export function PageScreen({
  cowork,
  port,
  id,
  pages,
  owner,
  people,
  nodes,
  pinned,
  pin,
  go,
  guard,
  changed,
  trashed,
  pickPage,
  move,
  shared,
  canvasImages,
  openAt,
  unread,
  notice,
  extras,
  focusTitle,
  titleFocused,
  offerViews,
  gone,
  find,
}: PageScreenProps) {
  const t = useT();
  const name = useName();
  const p = usePage(port, id);
  const [failure, setFailure] = useState<string>();
  const [historyOpen, setHistoryOpen] = useState(false);
  useReturnable("cowork.history", historyOpen, setHistoryOpen);
  const [preview, setPreview] = useState<Version | null>(null);
  const [dialog, setDialog] = useState<"export" | "publish" | "ask">();
  const [asked, setAsked] = useState<string>();
  // The page last saved as a template, which is said on it.
  const [templated, setTemplated] = useState<string>();
  // The rows the server last answered, and of which page.
  const [items, setItems] = useState<{ of: string; rows: Page[] }>();
  const titleRef = useRef<HTMLDivElement>(null);
  const restore = useRef<() => void>(() => {});

  // The node view of the page, which the desktop's own parts read; an
  // untitled page has none.
  const version = p.page?.version;
  const readNode = useCallback(
    () => cowork.node(id).catch(() => undefined),
    // A later version is read again.
    [cowork, id, version],
  );
  const nodeRead = useRead(readNode);
  const node = nodeRead.data;
  // Why the page's sharing could not be read, kept for the account it
  // names to be signed in to.
  const [unshown, setUnshown] = useState<unknown>();
  // The pages this one is under, which its sharing is said of: what was
  // read under others is read again.
  // Where it is, the tree says: a move made there leaves the open page's
  // own parent as it was.
  const lies = pages[id] ? pages[id].parent : p.page?.parent;
  const under: string[] = [];
  for (let at = lies; at; at = pages[at]?.parent) under.push(at);
  const place = under.join("/");
  const readSharing = useCallback(
    () =>
      cowork.sharing(id).then(
        (read) => {
          setUnshown(undefined);
          return { place, read };
        },
        (error: unknown) => {
          setUnshown(() => error);
          throw error;
        },
      ),
    [cowork, id, place],
  );
  const [earlier, setEarlier] = useState(false);
  // Counts the recoveries, each of which reads the comments anew.
  const [recovered, setRecovered] = useState(0);
  const sharingRead = useRead(readSharing);
  // What the last write answered.
  const [written, setWritten] = useState<typeof sharingRead.data>();
  useEffect(() => setWritten(undefined), [place]);
  const sharing = [written, sharingRead.data].find(
    (last) => last?.place === place,
  )?.read;
  // A write sent before a move answers of where the page was: its
  // sharing is read again.
  const placeNow = useRef(place);
  placeNow.current = place;
  const wrote = (read: PageSharing | undefined) => {
    if (placeNow.current !== place) sharingRead.refresh();
    else setWritten(read && { place, read });
  };
  useEffect(() => shared(sharing), [sharing]);

  const saved = useSavedTemplates(
    port,
    // Read where its cards are drawn: a blank page. A template offers
    // none, since the one picked would take its place.
    !port.stored(id)?.sheet?.asTemplate &&
      !!p.page?.blocks.every(
        (b) => b.type === "hidden" || (b.type === "p" && b.text === ""),
      ),
  );
  const shown = useShownView(p.page);
  const page = p.page && {
    ...p.page,
    ...(pages[id] && { parent: pages[id].parent }),
    ...(shown.picked && { collection: true }),
    // A folder shows its collection before there is anything in it.
    ...(node?.type === NodeType.NodeDrawer && { collection: true }),
    ...(p.shares.length > 0 && { share: p.shares }),
    ...(sharing?.listedOnly && { restricted: true, share: p.shares }),
    ...(sharing?.listedAbove && { restrictedBy: sharing.listedAbove }),
    ...(sharing?.publicLink && { publicLink: true }),
  };
  const all = page ? { ...pages, [id]: page } : pages;
  const showView = useRef(shown.showView);
  useEffect(() => {
    showView.current = shown.showView;
  });
  const viewable = !!p.page && canEdit(p.role);
  useEffect(() => {
    if (!viewable) return;
    offerViews?.((view) => showView.current(view));
    return () => offerViews?.();
  }, [viewable, offerViews]);
  // Whether this PC shares the page, which its own record says: the
  // sharing read from the platform is not there signed out or offline.
  const [record, setRecord] = useState<{ id: string; shared: boolean }>();
  useEffect(() => {
    let current = true;
    cowork.shared?.(id).then(
      (shared) => current && setRecord({ id, shared }),
      () => current && setRecord(undefined),
    );
    return () => {
      current = false;
    };
  }, [cowork, id, version, sharing, p.shares.length, unshown, recovered]);
  const view = shown.view ?? "list";
  useReturnable("cowork.view", view, shown.showView);
  const { sort, sortBy } = useShownSort(id, port.sorts);
  // The rows drawn of a long list; more as the person asks.
  const [shownRows, setShownRows] = useState(ROWS);
  const inside = childrenOf(all, id);
  // A table or a board is filtered and ordered by the server.
  const sorted = view === "list" && sort.by !== "order";
  useEffect(() => {
    if (view === "list" && !sorted) return;
    let current = true;
    port.queryView(id, view, { sort }).then(
      ({ pages: rows }) => current && setItems({ of: id, rows }),
      (error: unknown) => current && setFailure(message(error, t)),
    );
    return () => {
      current = false;
    };
  }, [port, id, view, pages, sorted, sort.by, sort.desc]);

  // Moves as the page is brought back from its history.
  const [returned, setReturned] = useState(0);
  const history = useVersions(port, id, historyOpen, setFailure, p.adopt);
  useEffect(() => {
    guard(p.leave);
    return () => guard(undefined);
  }, [p.leave]);
  const open = (to: string | null) => void p.leave(() => go(to));

  const write = <T,>(work: Promise<T>) => {
    setFailure(undefined);
    return work.then(
      (done) => {
        changed();
        return done;
      },
      (error: unknown) => {
        setFailure(t("cowork.writeFailed", { reason: message(error, t) }));
        throw error;
      },
    );
  };
  const quietly = (work: Promise<unknown>) => void work.catch(() => undefined);

  // One write to a page at a time, each over the version the one before
  // it left.
  const queue = useRef(Promise.resolve<unknown>(undefined));
  const inTurn = <T,>(work: () => Promise<T>) => {
    const next = queue.current.then(work, work);
    queue.current = next.catch(() => undefined);
    return write(next);
  };

  // Writes what `change` makes of a page's sheet and answers the sheet
  // as it then stands.
  const changeSheet = (
    of: string,
    change: (sheet: Sheet) => Sheet,
  ): Promise<Sheet> =>
    inTurn(async () => {
      const stored = await cowork.pages.get(of);
      const answered = await cowork.pages.setSheet(
        of,
        change(stored.sheet),
        stored.version,
      );
      const next = port.page(answered);
      if (of === id) p.adopt(next);
      return answered.sheet;
    });
  // A page's sheet has two lists of definitions: its children's, and
  // the page's own.
  type List = "properties" | "ownProperties";
  const addProp = async (
    of: string,
    title: string,
    kind: Kind,
    list: List = "properties",
  ) => {
    const sheet = await changeSheet(of, (sheet) => ({
      ...sheet,
      [list]: [...(sheet[list] ?? []), { id: "", name: title, kind } as never],
    }));
    return propDefs(sheet, list).at(-1)!;
  };
  const properties = (
    of: string,
    change: (
      defs: NonNullable<Sheet["properties"]>,
    ) => NonNullable<Sheet["properties"]>,
    list: List = "properties",
  ) =>
    quietly(
      changeSheet(of, (sheet) => ({
        ...sheet,
        [list]: change(sheet[list] ?? []),
      })),
    );
  const addOption = async (
    of: string,
    prop: string,
    title: string,
    list: List = "properties",
  ) => {
    const sheet = await changeSheet(of, (sheet) => ({
      ...sheet,
      [list]: (sheet[list] ?? []).map((d) =>
        d.id === prop
          ? {
              ...d,
              options: [
                ...(d.options ?? []),
                { id: "", name: title, color: "gray" } as never,
              ],
            }
          : d,
      ),
    }));
    return (
      propDefs(sheet, list)
        .find((d) => d.id === prop)
        ?.options?.at(-1)?.id ?? ""
    );
  };
  const setValue = (of: string, prop: string, value: Value | null) =>
    quietly(
      inTurn(async () => {
        const next = await port.setPageValues(of, { [prop]: value });
        if (of === id) p.adopt(next);
      }),
    );

  const drawn = !!page;
  useEffect(() => {
    if (!focusTitle || !drawn) return;
    titleRef.current?.focus();
    titleFocused();
  }, [focusTitle, drawn]);

  const status = (p.fault as { status?: number } | null)?.status;
  useEffect(() => {
    if (status === 403 || status === 404) gone?.();
  }, [status]);

  if (p.fault)
    return (
      <p role="alert" className="p-6 text-xs text-danger">
        {t("cowork.readFailed", { reason: message(p.fault, t) })}
      </p>
    );
  if (!page) return null;

  const stored = port.stored(id);
  if (stored?.kind === "chat_room")
    return node ? (
      <CoworkRoom
        key={id}
        cowork={cowork}
        room={node}
        nodes={nodes}
        everyone={people}
        open={(n) => go(n.id)}
        changed={changed}
      />
    ) : null;

  const parent = page.parent;
  const builtins: PropDef[] = BUILTINS.map((b) => ({
    ...b,
    name: t(b.name),
    builtin: true,
  }));
  // A collection lists its pages by the built-in properties too, and
  // each of its pages has them.
  const listed = page.collection
    ? { ...page, sheet: [...builtins, ...page.sheet] }
    : page;
  const above = parent ? all[parent] : undefined;
  const sheetAbove = above
    ? [...(above.collection ? builtins : []), ...above.sheet]
    : [];
  // The page above may keep a template for the pages there, which is
  // offered beside the saved ones (ADR-0436 decision 6).
  const template = parent ? port.stored(parent)?.sheet?.template : undefined;
  // Runs what has the server copy this page, once all that was typed is
  // kept, so the copy holds it.
  const copied = async <T,>(copy: () => Promise<T>): Promise<T> => {
    let made!: T;
    try {
      await p.afterSaves(async () => {
        made = await copy();
        return port.getPage(id);
      });
    } catch (error) {
      if (!(error instanceof NotSaved)) throw error;
      throw new Error(t("cowork.ui.templateUnsaved"));
    }
    return made;
  };
  const saveTemplate = () => {
    setTemplated(undefined);
    return quietly(
      write(copied(() => port.saveTemplate(id))).then(() => setTemplated(id)),
    );
  };
  const choose = (choice: Parameters<Port["choose"]>[1]) => {
    port.choose(id, choice);
    const now = port.stored(id);
    if (now) p.adopt(port.page(now));
  };
  // Makes a view the one the page opens with: the sheet's first, for
  // everyone. A server that knows no folders holds no list view, so
  // there a list is kept on this PC.
  const opensWith = (next: ViewType) => {
    shown.showView(next);
    if (next === "list" && !port.folders()) return choose({ view: next });
    port.choose(id, { view: undefined });
    quietly(
      changeSheet(id, (sheet) => {
        const views = sheet.views ?? [];
        const held = views.find((v) => String(v.layout) === next);
        const first = {
          ...(held ?? {
            id: next,
            name: next,
            layout: next,
            ...(next === "board" && { groupBy: page.group ?? "status" }),
            ...(next === "calendar" && { dateBy: page.dateProp ?? "when" }),
          }),
        };
        // An untouched table first says nothing, so one chosen takes
        // another ID.
        if (first.id === "table") first.id = "shown";
        return {
          ...sheet,
          views: [first, ...views.filter((v) => v !== held)] as Sheet["views"],
        };
      }),
    );
  };
  // The sheet and list that define a property of this page's values: the
  // parent's definition holds where both have its ID.
  const holds = (prop: string): [string, List] =>
    !sheetAbove.some((d) => d.id === prop) &&
    page.own?.some((d) => d.id === prop)
      ? [id, "ownProperties"]
      : [parent ?? id, "properties"];
  // A built-in property is renamed and removed nowhere.
  const own = (prop: string) => {
    if (!isBuiltin(prop)) return true;
    setFailure(t("cowork.builtin"));
    return false;
  };
  // The page opens showing the pages inside it as a table. Answers what
  // puts its views back, which leaves views changed again since alone.
  // Both wait for what was typed to be kept, since a view is written
  // over the page's version too.
  // The page as the write left it, for what is written after it.
  const setSheet = async (change: (sheet: Sheet) => Sheet) => {
    const stored = await cowork.pages.get(id);
    const next = change(stored.sheet);
    if (next === stored.sheet) return stored;
    const answered = await cowork.pages.setSheet(id, next, stored.version);
    changed();
    return answered;
  };
  const gather: NonNullable<PageActions["starts"]>["gather"] = async (
    make,
    layout,
  ) => {
    let before: Sheet["views"] = null;
    let wrote: Sheet;
    try {
      await p.afterSaves(async () => {
        const answered = await setSheet((sheet) => {
          before = sheet.views;
          const views = sheet.views ?? [];
          const held = views.find((v) => String(v.layout) === layout);
          return {
            ...sheet,
            views: [
              // An untouched table first says nothing, so it takes
              // another ID.
              {
                ...(held ?? {
                  name: layout,
                  layout,
                  ...(layout === "board" && { groupBy: "status" }),
                }),
                id: "shown",
              },
              ...views.filter((v) => v !== held),
            ] as Sheet["views"],
          };
        });
        wrote = answered.sheet;
        return port.page(answered);
      }, make);
    } catch (error) {
      if (error instanceof NotSaved) throw error;
      throw new Error(message(error, t));
    }
    const putBack = () =>
      p
        .afterSaves(async () =>
          port.page(
            await setSheet((sheet) =>
              JSON.stringify(sheet) === JSON.stringify(wrote)
                ? { ...sheet, views: before }
                : sheet,
            ),
          ),
        )
        .catch((error: unknown) => {
          if (!(error instanceof NotSaved)) throw error;
          throw new Error(t("cowork.ui.templateUnsaved"));
        });
    return () => quietly(write(putBack()));
  };
  // A page that is a folder shows what it holds (ADR-0439), so this is
  // gathering with the sheet's mark in place of a view.
  const toFolder: NonNullable<PageActions["starts"]>["folder"] = async (
    make,
  ) => {
    const set = async (on: boolean) => {
      const next = await port.setFolder!(id, on);
      changed();
      return next;
    };
    try {
      await p.afterSaves(() => set(true), make);
    } catch (error) {
      if (error instanceof NotSaved) throw error;
      throw new Error(
        (error as { code?: string }).code === "cowork.folder_unknown"
          ? t("cowork.noFolders")
          : message(error, t),
      );
    }
    return () => quietly(write(p.afterSaves(() => set(false))));
  };
  // What may be made a folder is what the tree's menu offers it for.
  const folderable =
    !!port.setFolder &&
    port.folders() &&
    stored?.kind === "page" &&
    holdsFolder(all, page.parent) &&
    !["assignee", "status", "accountable", "when"].some(
      (of) => of in page.values,
    );
  const actions: PageActions = {
    go: open,
    setTitle: p.setTitle,
    setBlocks: p.setBlocks,
    showView: shown.showView,
    setValue: (prop, value) => setValue(id, prop, value),
    handTo: () => setDialog("ask"),
    addOption: (prop, title) => {
      const [of, list] = holds(prop);
      return addOption(of, prop, title, list);
    },
    // A page with nothing above it takes the property for itself alone,
    // where whoever keeps the page answers a list of its own.
    addProp:
      parent || page.own
        ? (title: string, kind: Kind) =>
            (parent
              ? addProp(parent, title, kind)
              : addProp(id, title, kind, "ownProperties")
            ).then(
              () => true,
              // The turn said why.
              () => false,
            )
        : undefined,
    renameProp: (prop, title) => {
      if (!own(prop)) return;
      const [of, list] = holds(prop);
      properties(
        of,
        (defs) => defs.map((d) => (d.id === prop ? { ...d, name: title } : d)),
        list,
      );
    },
    removeProp: (prop) => {
      if (!own(prop)) return;
      const [of, list] = holds(prop);
      properties(of, (defs) => defs.filter((d) => d.id !== prop), list);
    },
    trash: () =>
      quietly(
        write(port.trashPage(id)).then(() => {
          trashed(id, page.title);
          go(parent);
        }),
      ),
    ...(stored?.kind !== "file" && {
      duplicate: () =>
        quietly(
          inTurn(async () => {
            open(
              await copied(() =>
                duplicatePage(port, cowork, id, (name) =>
                  t("cowork.copyOf", { name }),
                ),
              ),
            );
          }),
        ),
    }),
    applyTemplate: (of) => {
      if (of === parent) {
        if (template) p.setBlocks(fromMarkdown(template, port.viewer()));
        return;
      }
      // A page of its own is made from the template, in one write that
      // tells nobody it names. The blank one it was picked on goes where
      // nothing at all is in it; the new one opens whether or not it did.
      const narrowed = sharing?.listedOnly || sharing?.publicLink;
      const titled = p.page?.title.trim();
      quietly(
        write(port.startTemplate(of, parent, id)).then(async (made) => {
          if (!narrowed && !titled && (await nothingIn(port, id)))
            await write(port.trashPage(id)).catch(() => undefined);
          open(made.id);
        }),
      );
    },
    // A canvas has no lines.
    ...((stored?.kind ?? "page") === "page" && {
      starts: {
        write: p.write,
        gather,
        ...(folderable && { folder: toFolder }),
      },
      ...(!page.trashed && {
        copiesTemplate: true,
        saveTemplate,
        ...(!stored?.sheet?.asTemplate && {
          newTemplate: () =>
            quietly(write(port.saveTemplate(id)).then((made) => open(made.id))),
        }),
      }),
    }),
    setShare: (grants, restricted) =>
      quietly(
        // No grants is "same as above", which narrows nothing.
        write(p.share(grants ?? [], grants ? restricted : false)).then(() => {
          if (port.tookEarlier(id)) setEarlier(true);
          // The write answers the sharing as it now stands.
          wrote(port.wrote(id));
        }),
      ),
    // Publishing is the sharing's public link (ADR-0299): the ⋯ holds
    // the dialog with the link to copy.
    ...(cowork.publish &&
      node &&
      shareable(node) &&
      sharing && {
        setPublicLink: (on: boolean) => {
          const change = on ? cowork.publish : cowork.unpublish;
          if (change) quietly(change(id).then(wrote));
        },
      }),
    retrySave: () => void p.retry(),
    resolveSave: p.resolve,
    // The page's comments open their own list.
    toggleChat: () => {},
  };

  const blockActions: BlocksActions = {
    go: open,
    setBlocks: p.setBlocks,
    setView: opensWith,
    createPage: (title) =>
      inTurn(async () => {
        const made = await port.createPage(id, inside.at(-1)?.id);
        if (title) await port.changePage(made.id, { title }, made.version);
        return made.id;
      }),
    pickPage,
    focusTitle: () => titleRef.current?.focus(),
  };

  // Until the server answers an order just picked, the rows before
  // stay: the ones it answered of this page, or else the page's own.
  const answered = items?.of === id ? items.rows : undefined;
  const rows =
    view === "list"
      ? sorted
        ? (answered ?? inside)
        : inside
      : (answered ?? []);
  // A calendar and a board draw every row; a list and a table draw more
  // as asked.
  const cut = view === "list" || view === "table";
  const collection: CollectionActions = {
    go: open,
    mayWrite: (child) => {
      const role = port.stored(child.id)?.role;
      return role === "edit" || role === "manage";
    },
    sortBy,
    find: () => find(id),
    layouts: port.layouts,
    peek: (child) =>
      port.getPage(child).then((read) =>
        read.blocks
          .filter((b) => b.type !== "hidden")
          .map((b) => plain(b.text))
          .filter(Boolean)
          .join("\n"),
      ),
    ...(cut &&
      rows.length > shownRows && {
        showMore: () => setShownRows((n) => n + ROWS),
      }),
    trash: (child) =>
      quietly(
        write(port.trashPage(child)).then(() =>
          trashed(child, all[child]?.title ?? ""),
        ),
      ),
    move: (child) =>
      pickPage(
        (picked) => {
          if (typeof picked === "string") move(child, picked);
        },
        {
          allow: moveTargets(all, child, (to) => {
            const role = port.stored(to.id)?.role;
            return role === "edit" || role === "manage";
          }),
          top: () => move(child, null),
        },
      ),
    create: (values) =>
      inTurn(async () => {
        const made = await port.createPage(id, inside.at(-1)?.id);
        if (Object.keys(values).length)
          await port.setPageValues(made.id, values);
        return made.id;
      }),
    showView: shown.showView,
    setView: opensWith,
    setTitle: (child, title) =>
      inTurn(async () => {
        const now = await cowork.pages.get(child);
        await port.changePage(child, { title }, now.version);
      }),
    setValue: (child, prop, value) => setValue(child, prop, value),
    movePage: (child, before) =>
      quietly(
        inTurn(() => port.movePage(child, id, follows(all, id, child, before))),
      ),
    moveProp: (prop, before) => {
      if (!own(prop)) return;
      properties(id, (defs) => {
        const next = defs.filter((d) => d.id !== prop);
        const moved = defs.find((d) => d.id === prop);
        // The built-in columns stand first: before one of them is first
        // of the page's own.
        const at =
          before && isBuiltin(before)
            ? 0
            : next.findIndex((d) => d.id === before);
        if (moved) next.splice(at < 0 ? next.length : at, 0, moved);
        return next;
      });
    },
    addProp: (title, kind) => addProp(id, title, kind),
    renameProp: (prop, title) => {
      if (own(prop))
        properties(id, (defs) =>
          defs.map((d) => (d.id === prop ? { ...d, name: title } : d)),
        );
    },
    removeProp: (prop) => {
      if (own(prop))
        properties(id, (defs) => defs.filter((d) => d.id !== prop));
    },
    addOption: (prop, title) => addOption(id, prop, title),
    setGroup: (group) => choose({ group }),
    setDateProp: (dateProp) => choose({ dateProp }),
    setColumns: (columns) => choose({ columns }),
    handTo: open,
  };

  const ask =
    node && askable(node) && cowork.askBot
      ? () => {
          setAsked(undefined);
          setDialog("ask");
        }
      : undefined;
  const extra: MoreItem[] = [];
  // Listed in the Share dialog; see PageView.
  const sent: MoreItem[] = [];
  // A file and a canvas have no lines to send out as text.
  const worded = stored?.kind !== "file" && stored?.kind !== "canvas";
  if (node) {
    extra.push({
      id: "pin",
      label: pinned ? t("cowork.unpin") : t("cowork.pin"),
      key: "p",
      run: () => pin(!pinned),
    });
    if (worded)
      sent.push({
        id: "export",
        label: t("cowork.export"),
        key: "e",
        run: () => setDialog("export"),
      });
    if (cowork.publish && shareable(node) && sharing)
      sent.push({
        id: "publish",
        label: sharing.publicLink ? t("cowork.published") : t("cowork.publish"),
        key: "u",
        run: () => setDialog("publish"),
      });
    // A reader has no command menu to ask from, so the ⋯ holds it.
    if (ask && !canEdit(p.role))
      extra.push({ id: "ask", label: t("cowork.ask"), key: "a", run: ask });
  }
  return (
    <>
      {failure && (
        <p role="alert" className="px-6 pt-2 text-xs text-danger">
          {failure}
        </p>
      )}
      <CommentRecovery
        cowork={cowork}
        id={id}
        sharingFault={unshown}
        unread={unread}
        done={() => {
          setUnshown(undefined);
          setWritten(undefined);
          sharingRead.refresh();
          setRecovered((n) => n + 1);
        }}
      />
      {earlier && sharing?.shared !== false && (
        <p role="status" className="px-6 pt-2 text-xs text-muted-foreground">
          {t("cowork.earlierComments")}
        </p>
      )}
      <PageView
        key={recovered}
        templates={[
          ...(parent && template && (stored?.kind ?? "page") === "page"
            ? [
                {
                  id: parent,
                  name: t("cowork.templateOf", {
                    name: all[parent]?.title ?? "",
                  }),
                  lines: fromMarkdown(template, port.viewer()).map(
                    (b) => b.type,
                  ),
                },
              ]
            : []),
          ...saved,
        ]}
        page={page}
        pages={all}
        notice={notice}
        sheet={sheetAbove}
        role={p.role}
        // A page of one's own has no organization.
        orgDefault={owner ? undefined : "edit"}
        owner={owner}
        save={p.save}
        kept={p.kept}
        unplaced={p.unplaced}
        here={[]}
        chats={0}
        chatOpen={false}
        comments={{
          saved: p.saved,
          reread: p.reread,
          openAt,
          // No task is made of a comment on a page that is shared from
          // this PC (ADR-0379 decision 10).
          makesTasks: !owner || (record?.id === id && !record.shared),
        }}
        preview={preview}
        openHistory={(focus) => {
          restore.current = focus;
          setHistoryOpen(true);
        }}
        closePreview={() => setPreview(null)}
        titleRef={titleRef}
        actions={actions}
        moreExtra={extra}
        shareExtra={sent}
        textless={!worded}
        widths={port.widths}
        restrictable={!owner}
        restrictionUnread={!sharing}
        managers={
          cowork.managers && {
            read: () => cowork.managers!(id),
            of: sharing,
          }
        }
        shareable={!node || shareable(node)}
        shareNote={cowork.storage === "pc" ? t("cowork.shareCopy") : undefined}
        sharesUnread={
          p.sharesUnread ? () => quietly(p.readShares()) : undefined
        }
        body={(blocks, readOnly) =>
          stored?.kind === "canvas" ? (
            <CanvasBody
              key={id}
              cowork={cowork}
              id={id}
              readOnly={readOnly}
              images={canvasImages}
              changed={changed}
            />
          ) : stored?.kind === "file" ? (
            <FilePage
              key={id}
              page={id}
              version={version}
              readOnly={readOnly}
            />
          ) : (
            <Blocks
              people={p.people}
              stamp={returned}
              page={{ ...page, blocks }}
              extras={[
                ...(ask
                  ? [
                      {
                        id: "ask",
                        label: t("cowork.ask"),
                        also: "bot ai ask agent 봇",
                        icon: BotIcon,
                        group: "slash.bots" as const,
                        run: ask,
                      },
                    ]
                  : []),
                ...extras,
              ]}
              readOnly={readOnly}
              titleOf={(of) => all[of]?.title}
              actions={blockActions}
              botActions={{
                bots: [],
                ask: () => {},
                takeBack: () => {},
                taskStart: () => undefined,
              }}
            />
          )
        }
        inside={(readOnly) => (
          <Collection
            page={listed}
            view={view}
            sort={sort}
            items={cut ? rows.slice(0, shownRows) : rows}
            counts={Object.fromEntries(
              inside.map((c) => [c.id, childrenOf(all, c.id).length]),
            )}
            readOnly={readOnly}
            actions={collection}
          />
        )}
        footer={
          <div className="mt-8 flex flex-col gap-4">
            {node?.type === NodeType.NodeFile && !node.file && (
              <p className="text-sm text-muted-foreground">
                {t("cowork.noFile")}
              </p>
            )}
            {node && (
              <ItemFields
                node={node}
                people={people}
                rooms={nodes.filter((n) => n.type === NodeType.NodeChatRoom)}
                change={(item) =>
                  write(
                    cowork
                      .change(id, {
                        body: null,
                        version: node.version,
                        properties: null,
                        drawer: null,
                        schedule: item.schedule ?? null,
                        todo: item.todo ?? null,
                      })
                      // The next save is over what the node says now.
                      .catch((error: unknown) => {
                        if (codeOf(error)?.code !== "document.conflict")
                          throw error;
                        nodeRead.refresh();
                        throw new Error(t("cowork.saveStale"));
                      }),
                  )
                }
              />
            )}
            {node && (
              <Backlinks cowork={cowork} id={id} open={(n) => open(n.id)} />
            )}
            {asked && (
              <p role="status" className="text-xs text-muted-foreground">
                {asked}
              </p>
            )}
            {templated === id && (
              <p role="status" className="text-xs text-muted-foreground">
                {t("cowork.templateSaved")}
              </p>
            )}
            {cowork.storage === "pc" && sharing?.shared && (
              <CopyUsage sharing={sharing} />
            )}
          </div>
        }
      />
      <LeaveDialog leaving={p.leaving} />
      <History
        readOnly={p.role === "view" || p.role === "comment"}
        open={historyOpen}
        close={() => {
          setHistoryOpen(false);
          setPreview(null);
        }}
        closed={() => restore.current()}
        preview={setPreview}
        versions={history.versions}
        hasChildren={inside.length > 0}
        actions={{
          ...history.actions,
          restore: async (at, options) => {
            const kept = await history.actions.restore(at, options);
            setReturned((n) => n + 1);
            changed();
            return kept;
          },
          takeBack: async (who, since) => {
            const kept = await history.actions.takeBack(who, since);
            setReturned((n) => n + 1);
            return kept;
          },
        }}
      />
      {history.fault && (
        <p role="alert" className="px-6 text-xs text-danger">
          {message(history.fault, t)}
        </p>
      )}
      {dialog === "export" && node && (
        <ExportDialog
          cowork={cowork}
          node={node}
          close={() => setDialog(undefined)}
        />
      )}
      {dialog === "publish" && node && sharing && cowork.publish && (
        <PublishDialog
          cowork={cowork}
          node={node}
          sharing={sharing}
          changed={wrote}
          close={() => setDialog(undefined)}
        />
      )}
      {dialog === "ask" && node && (
        <AskDialog
          cowork={cowork}
          node={node}
          sent={(bot) =>
            setAsked(t("cowork.asked", { name: bot.name || name(bot.id) }))
          }
          close={() => setDialog(undefined)}
        />
      )}
    </>
  );
}
