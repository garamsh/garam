import { Blocks, type BlocksActions } from "@garam/design/cowork/blocks/blocks";
import { Collection } from "@garam/design/cowork/collection/collection";
import { useShownView } from "@garam/design/cowork/collection/use-shown-view";
import { useEnv } from "@garam/design/cowork/env/env";
import { FilePage } from "@garam/design/cowork/files/file-page";
import { PageTasks } from "@garam/design/page-tasks/lines";
import { History } from "@garam/design/cowork/history/history";
import { useVersions } from "@garam/design/cowork/history/use-versions";
import { fromMarkdown } from "@garam/design/cowork/editor/markdown";
import { LeaveDialog } from "@garam/design/cowork/page/leave-dialog";
import {
  PageView,
  type PageActions,
} from "@garam/design/cowork/page/page-view";
import { useReturnable } from "../menu/places";
import { useSavedTemplates } from "./useSavedTemplates";
import { usePage } from "@garam/design/cowork/page/use-page";
import type {
  Kind,
  Page,
  PropDef,
  Version,
  ViewType,
} from "@garam/design/cowork/port/model";
import { canEdit, childrenOf } from "@garam/design/cowork/tree/tree";
import type { SlashExtra } from "@garam/design/cowork/editor/slash-menu";
import { BotIcon } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";

import type { CanvasImages } from "./canvasImages";
import { CommentRecovery } from "./CommentRecovery";
import type { UnreadComments } from "../core/comments";
import {
  type CoworkNode,
  type CoworkSpace,
  NodeType,
  type PageSharing,
  type Person,
} from "../core/coworkCore";
import { CanvasBody } from "./CoworkDesk";
import { BUILTINS, isBuiltin } from "./coworkModel";
import type { Port } from "./coworkPort";
import { CoworkRoom } from "./CoworkRoom";
import { duplicatePage } from "./duplicatePage";
import { shareable } from "./CoworkShare";
import { pageCollection, useInside } from "./pageCollection";
import { PageFooter } from "./PageFooter";
import { type PageDialog, PageDialogs, pageMenu } from "./PageMenu";
import { pageStarts } from "./pageStarts";
import { usePageSharing } from "./usePageSharing";
import { type List, useSheetWrites } from "./useSheetWrites";
import { useT } from "../i18n";
import { useBotsHere } from "../lib/platform";
import { message } from "../lib/message";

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
  const botsHere = useBotsHere();
  const { pageTasks } = useEnv();
  const t = useT();
  const p = usePage(port, id, changed);
  const [failure, setFailure] = useState<string>();
  const [historyOpen, setHistoryOpen] = useState(false);
  useReturnable("cowork.history", historyOpen, setHistoryOpen);
  const [preview, setPreview] = useState<Version | null>(null);
  const [dialog, setDialog] = useState<PageDialog>();
  const [asked, setAsked] = useState<string>();
  // The page last saved as a template, which is said on it.
  const [templated, setTemplated] = useState<string>();
  const titleRef = useRef<HTMLDivElement>(null);
  const restore = useRef<() => void>(() => {});

  const {
    version,
    node,
    nodeRead,
    sharing,
    record,
    wrote,
    unshown,
    earlier,
    setEarlier,
    recovered,
    reread,
  } = usePageSharing(cowork, id, pages, p.page, shared, p.shares.length);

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
  const { view, sort, sortBy, shownRows, showMore, inside, rows, cut } =
    useInside(port, id, all, pages, shown, setFailure);

  // Moves as the page is brought back from its history.
  const [returned, setReturned] = useState(0);
  const history = useVersions(port, id, historyOpen, setFailure, p.adopt);
  useEffect(() => {
    guard(p.leave);
    return () => guard(undefined);
  }, [p.leave]);
  const open = (to: string | null) => void p.leave(() => go(to));

  const {
    write,
    quietly,
    inTurn,
    changeSheet,
    addProp,
    properties,
    addOption,
    setValue,
  } = useSheetWrites(cowork, port, id, p.adopt, changed, setFailure);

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
  const {
    template,
    copied,
    saveTemplate,
    applyTemplate,
    gather,
    folderable,
    toFolder,
  } = pageStarts({
    cowork,
    port,
    id,
    p,
    all,
    page,
    parent,
    stored,
    narrowed: !!(sharing?.listedOnly || sharing?.publicLink),
    changed,
    open,
    write,
    quietly,
    setTemplated,
    t,
  });
  // The sheet and list that define a property of this page's values: the
  // parent's definition holds where both have its ID.
  const holds = (prop: string): [string, List] =>
    !sheetAbove.some((d) => d.id === prop) &&
    page.own?.some((d) => d.id === prop)
      ? [id, "ownProperties"]
      : [parent ?? id, "properties"];
  const own = (prop: string) => {
    if (!isBuiltin(prop)) return true;
    setFailure(t("cowork.builtin"));
    return false;
  };
  const { collection, opensWith } = pageCollection({
    cowork,
    port,
    id,
    p,
    page,
    all,
    inside,
    rows,
    cut,
    shownRows,
    showMore,
    sortBy,
    shown,
    own,
    open,
    find,
    move,
    pickPage,
    trashed,
    write,
    quietly,
    inTurn,
    changeSheet,
    addProp,
    properties,
    addOption,
    setValue,
  });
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
    applyTemplate,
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

  const { ask, extra, sent, worded } = pageMenu({
    cowork,
    node,
    sharing,
    kind: stored?.kind,
    role: p.role,
    pinned,
    pin,
    setDialog,
    setAsked,
    t,
    botsHere,
  });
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
        done={reread}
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
          <>
            {pageTasks && (stored?.kind ?? "page") === "page" && !preview && (
              <div className="mt-6">
                <PageTasks
                  key={id}
                  port={pageTasks.port}
                  page={id}
                  openTask={pageTasks.open}
                />
              </div>
            )}
            <PageFooter
              cowork={cowork}
              id={id}
              node={node}
              people={people}
              nodes={nodes}
              sharing={sharing}
              asked={asked}
              templated={templated === id}
              write={write}
              stale={nodeRead.refresh}
              open={open}
            />
          </>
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
      <PageDialogs
        cowork={cowork}
        node={node}
        sharing={sharing}
        dialog={dialog}
        close={() => setDialog(undefined)}
        shared={wrote}
        setAsked={setAsked}
      />
    </>
  );
}
