import { CoworkProvider } from "@garam/design/cowork/env/env";
import {
  Palette,
  type PaletteCommand,
} from "@garam/design/cowork/palette/palette";
import type { Page, Role } from "@garam/design/cowork/port/model";
import type { Named } from "@garam/design/cowork/port/port";
import { CoworkMenu } from "@garam/design/cowork/menu/cowork-menu";
import { PageTree } from "@garam/design/cowork/tree/page-tree";
import { EMPTY_MENU } from "@garam/design/cowork/tree/sections";
import { moveTargets, canEdit } from "@garam/design/cowork/tree/tree";
import { sendToFolder } from "@garam/design/cowork/files/folder-uploads";
import { SkillsProvider } from "@garam/design/skills/env";
import { SkillPageLine } from "@garam/design/skills/page-line";
import { SkillsStart } from "@garam/design/skills/start";
import { useHeldScroll } from "@garam/design/hooks/use-held";
import { cn } from "@garam/design/lib/class-names";
import { MenuEntry } from "@garam/design/menu/entry";
import { MenuProvider } from "@garam/design/menu/env";
import { FolderIcon } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";

import { useReturnable } from "../menu/places";
import type { CanvasImages } from "./canvasImages";
import {
  type CoworkCore,
  type CoworkNode,
  type CoworkSpace,
  NodeType,
  type PageSharing,
  depthOf,
} from "../core/coworkCore";
import { Trash } from "./CoworkDesk";
import { skillsPort, useSkills, useSkillsEnv } from "../skills/skillsPort";
import type { TaskFrame } from "./taskFrame";
import { FilesPane, HomePane } from "./CoworkHomePane";
import { type OfferViews, PageScreen } from "./CoworkPageScreen";
import { kindIcon, TypePicker } from "./CoworkPicker";
import { withoutFiles, withoutTasks } from "./coworkModel";
import { useT } from "../i18n";
import { InColumn } from "../menu/ListColumn";
import { Toast, type Undoable } from "../components/Toast";
import { SharedPageScreen } from "./SharedPageScreen";
import { SharedGroup, useSharedWithMe } from "./SharedWithMe";
import { useRead } from "../lib/useRead";
import { type Place, keptFor, type CoworkOpening } from "./coworkKept";
import { useFavorites } from "./useFavorites";
import { useSpacePages } from "./useSpacePages";
import { useMovePage, MoveAsk } from "./useMovePage";
import { usePageActions } from "./usePageActions";
import { useSpaceEnv, OWNER } from "./useSpaceEnv";

// What the / menu makes besides pages and blocks.
const MADE = [
  [NodeType.NodeChatRoom, "cowork.newRoom", "chat room 채팅 방"],
  [NodeType.NodeSchedule, "cowork.newSchedule", "schedule event 일정"],
  [NodeType.NodeCanvas, "cowork.newCanvas", "canvas draw 캔버스 그림"],
] as const;

// Where what is asked for beside the current node is made. This PC's
// store lets a folder alone hold a node, so beside a page it is the
// folder the page is in, and the top where it is in none.
function holderOf(
  nodes: CoworkNode[],
  current: CoworkNode | undefined,
  storage: CoworkSpace["storage"],
) {
  if (storage !== "pc") return current;
  let at = current;
  while (at && at.type !== NodeType.NodeDrawer) {
    const up = at.path.slice(0, Math.max(at.path.lastIndexOf("/"), 0));
    at = nodes.find((n) => n.path === up);
  }
  return at;
}

// The trash of the space beside the one shown.
function OtherTrash({
  core,
  space,
  owner,
  name,
  changed,
}: {
  core: CoworkCore;
  space: string;
  owner: string;
  name: string;
  changed: () => void;
}) {
  const cowork = useMemo(() => core.coworkSpace(space), [core, space]);
  const own = keptFor(core, space, space === "" ? "" : owner);
  return (
    <Trash cowork={cowork} port={own.port} name={name} changed={changed} />
  );
}

// The shared screens (ADR-0370) over the core's bindings, with the
// desktop's own parts beside them.
export function SpaceCowork({
  owner = "",
  core,
  space,
  title,
  canvasImages,
  opening,
  openLink,
  offerViews,
  offerCommands,
  inMenu = false,
  column,
  away,
  otherTrash,
  home,
  taskFrame = ({ children }) => children(undefined),
}: {
  // Gives the documents their tasks; absent where there are none.
  taskFrame?: TaskFrame;
  offerViews?: OfferViews;
  // Offers the palette what Cowork does beside its own commands.
  offerCommands?: (commands?: PaletteCommand[]) => void;
  // The tree stands in Cowork's own menu, which names it already.
  inMenu?: boolean;
  // The tree stands in the new frame's column, as one part under
  // `heading`, with the favorites in `favorites`.
  column?: { heading: string; favorites: HTMLElement | null };
  // The list alone, beside another space's screen: what it would show
  // is asked of the app.
  away?: (opening: CoworkOpening) => void;
  // The new frame's first tab, drawn where no page is open: its head,
  // over `list` or else the space's own home.
  home?: { head: React.ReactNode; list?: React.ReactNode };
  // The other space whose trash is listed under this one's.
  otherTrash?: { space: string; name: string; changed: () => void };
  // The account an organization's Cowork is, empty for the person's.
  owner?: string;
  core: CoworkCore;
  // Opens an address in the person's browser.
  openLink: (url: string) => void;
  // The organization's id, empty for the person's own space.
  space: string;
  // The space's name.
  title: string;
  // The images of a canvas node, which the hub keeps for a canvas that
  // was a document of this PC (ADR-0300); absent where none is kept.
  canvasImages?: (id: string) => CanvasImages;
  // A node to open, as the search found it, a page at a comment on it,
  // as a notice named it, or what the menu or the search asks Cowork
  // to do: a new object each time.
  opening?: CoworkOpening;
}) {
  const t = useT();
  const menuEnv = useMemo(() => ({ t }), [t]);
  const cowork = useMemo(() => core.coworkSpace(space), [core, space]);
  const people = useRead(cowork.people);
  const viewer =
    space === ""
      ? OWNER
      : ((people.data ?? []).find((one) => one.you)?.id ?? "");
  const own = keptFor(core, space, owner);
  own.viewer = viewer || own.viewer;
  const port = own.port;
  const readNotices = useCallback(() => cowork.pages.notices(), [cowork]);
  const notices = useRead(readNotices).data;
  const [place, setPlace] = useState<Place>(() =>
    away ? { at: "home" } : own.place,
  );
  if (!away) own.place = place;
  // Where the screen was left, forgotten if that page is there no more.
  const [left] = useState(() => own.place);
  const treeScroll = useHeldScroll({ org: space, screen: "coworkTree" });
  const pageScroll = useHeldScroll({
    org: space,
    screen: "cowork",
    id: place.at === "page" ? place.id : place.at,
  });
  const [failure, setFailure] = useState<string>();
  const { pages, read, folders, tree, pins, changed, write } = useSpacePages(
    own,
    cowork,
    setFailure,
  );
  const { menu, changeMenu, favorites, setFavorite } = useFavorites({
    cowork,
    space,
    pins: pins.data,
    write,
    setFailure,
  });
  // The choice of a page to link, while it is being made.
  const [palette, setPalette] = useState<{
    pick: (picked: string | { title: string }) => void;
    allow?: (page: Page) => boolean;
    top?: () => void;
    under?: (query: string) => Promise<Named[]>;
  }>();
  // The page just made, whose title takes the focus.
  const [made, setMade] = useState<string>();
  // An organization's skills, where its server has them.
  const skills = useSkills(core.skills, owner, space);
  const skillsEnv = useSkillsEnv();
  const skillsCalls = useMemo(
    () => core.skills && skillsPort(core.skills, owner),
    [core, owner],
  );
  // The skills' row is open while the organization has made none.
  const [starting, setStarting] = useState(false);
  // The + is open, at the folder's default type or the one asked for.
  const [adding, setAdding] = useState<{
    type?: NodeType;
    // Puts a link to what is made where it was asked for.
    link?: (id: string, name: string) => void;
  }>();
  const [gone, setGone] = useState<Undoable>();
  const [sharing, setSharing] = useState<PageSharing>();
  const { moveAndSay, asking, setAsking, moved, setMoved } = useMovePage({
    cowork,
    port,
    pages,
    space,
    title,
    write,
    setFailure,
    clearGone: () => setGone(undefined),
  });

  // How the open page is left: it holds an edit that is not kept yet.
  const leaving = useRef<(go: () => void) => unknown>(undefined);
  const move = (to: Place) => {
    const set = () => {
      setStarting(false);
      setPlace(to);
    };
    if (leaving.current) void leaving.current(set);
    else set();
  };
  // Back and Forward leave the page as a click would, keeping its edit.
  useReturnable(away ? `cowork.list ${space}` : "cowork.place", place, move);
  const show = (id: string | null) => {
    setStarting(false);
    setPlace(id ? { at: "page", id } : { at: "home" });
  };
  // The comment the page is opened at.
  const [openAt, setOpenAt] = useState<{ page: string; comment: string }>();
  const go = (id: string | null, comment?: string) => {
    if (away) return away(id ? { id, comment } : { ask: "home" });
    setOpenAt(id && comment ? { page: id, comment } : undefined);
    move(id ? { at: "page", id } : { at: "home" });
  };
  const current = place.at === "page" ? place.id : null;
  const {
    newPage,
    newFolder,
    setFolder,
    mayBeFolder,
    sayTrashed,
    trashFromTree,
    duplicateFromTree,
  } = usePageActions({
    cowork,
    port,
    pages,
    current,
    folders,
    offerCommands,
    leaving,
    go: (id) => go(id),
    write,
    changed,
    setFailure,
    setMade,
    setGone,
    clearMoved: () => setMoved(undefined),
  });
  useEffect(() => {
    if (!opening || own.opened === opening) return;
    own.opened = opening;
    if ("id" in opening) return go(opening.id, opening.comment);
    if ("upload" in opening) return sendToFolder(env, "", opening.upload);
    if ("share" in opening) return move({ at: "shared", share: opening.share });
    switch (opening.ask) {
      case "home":
        return go(null);
      case "trash":
        return move({ at: "trash" });
      case "page":
        return void newPage(current);
      case "top":
        return void newPage(null);
      case "folder":
        return void newFolder();
      case "skills":
        return startSkills();
      default:
        setAdding({ type: opening.ask });
    }
  }, [opening]);

  const openPalette = (
    pick: (picked: string | { title: string }) => void,
    narrow?: Omit<NonNullable<typeof palette>, "pick">,
  ) => setPalette({ pick, ...narrow });

  const nodes = tree.data ?? [];
  const currentNode = nodes.find((n) => n.id === current);
  const pinned = favorites.flatMap((id) => (pages[id] ? [pages[id]] : []));
  // The tree and the choice of a page to link leave out tasks and what
  // is under them.
  const plain = Object.fromEntries(
    withoutFiles(withoutTasks(Object.values(pages))).map((p) => [p.id, p]),
  );
  const shared = useSharedWithMe(core, space, plain);
  // A skill's page: one under the skills' page, or one applied before,
  // wherever it was moved since.
  const skillOf = (id: string) => {
    const parent = pages[id]?.parent;
    return (
      (!!parent && pages[parent]?.reserved === "skills") ||
      !!skills.data?.items.some((one) => one.id === id)
    );
  };
  const startSkills = () => {
    if (away) return away({ ask: "skills" });
    const open = () => setStarting(true);
    if (leaving.current) void leaving.current(open);
    else open();
  };
  // What TypePicker makes a room, a schedule or a to-do in.
  const holder = holderOf(nodes, currentNode, cowork.storage);
  const into = holder?.path ?? "";

  const { env, unread } = useSpaceEnv({
    core,
    space,
    owner,
    port,
    files: own.files,
    viewer,
    people: people.data,
    sharing,
    pages,
    go,
    openLink,
  });

  // An organization's tree stands in Cowork's own menu; the person's
  // documents keep theirs under the menu's row.
  const listed = (tree: React.ReactNode) =>
    space === "" || column ? (
      tree
    ) : (
      <MenuProvider env={menuEnv}>
        <CoworkMenu
          words={{
            recent: t("cowork.home"),
            favorites: t("star.favorites"),
            pages: env.t("pages"),
            untitled: t("cowork.untitled"),
          }}
          sectioned
          recent={{ onSelect: () => go(null), current: place.at === "home" }}
          files={{
            label: t("cowork.files"),
            onSelect: () => move({ at: "files" }),
            current: place.at === "files",
          }}
          favorites={pinned.map((p) => ({
            id: p.id,
            icon: p.folder ? FolderIcon : kindIcon(port.stored(p.id)?.kind),
            title: p.title,
            current: current === p.id,
            onSelect: () => go(p.id),
          }))}
        >
          {tree}
        </CoworkMenu>
      </MenuProvider>
    );

  const Listed = inMenu ? "div" : "nav";
  const favoriteRows = pinned.map((p) => (
    <MenuEntry
      key={p.id}
      icon={kindIcon(port.stored(p.id)?.kind)}
      label={p.title || t("cowork.untitled")}
      current={!!column && current === p.id}
      onSelect={() => go(p.id)}
      page
    />
  ));

  return taskFrame({
    core,
    space,
    spaceName: title,
    pages: port,
    titleOf: (id) => pages[id]?.title,
    openPage: go,
    children: (tasks) => (
      <CoworkProvider env={{ ...env, pageTasks: tasks }}>
        <SkillsProvider env={skillsEnv}>
          {column?.favorites &&
            createPortal(
              <MenuProvider env={menuEnv}>{favoriteRows}</MenuProvider>,
              column.favorites,
            )}
          <InColumn>
            <Listed
              // The column scrolls the two spaces' lists as one.
              ref={column ? undefined : treeScroll}
              aria-label={inMenu ? undefined : title}
              className={cn(
                "flex flex-col gap-1",
                !column && "min-h-0 flex-1 overflow-y-auto",
                // Out to the column's edges: a tree row under a menu's
                // row starts where the menu's own rows do.
                space === "" && !column && "-ml-4",
              )}
            >
              {space === "" && !column && pinned.length > 0 && (
                <MenuProvider env={menuEnv}>
                  <section aria-label={t("cowork.pinned")}>
                    <p
                      aria-hidden
                      className="mt-3 flex min-h-8 items-center px-3 text-xs font-[550] text-muted-foreground select-none"
                    >
                      {t("cowork.pinned")}
                    </p>
                    <ul className="flex flex-col">{favoriteRows}</ul>
                  </section>
                </MenuProvider>
              )}
              {listed(
                <>
                  <PageTree
                    pages={shared.tree}
                    current={starting ? null : current}
                    skills={
                      skills.data && { current: starting, onOpen: startSkills }
                    }
                    roleOn={(p) => (port.stored(p.id)?.role as never) ?? null}
                    rules={{
                      owner: space === "" ? OWNER : "",
                      orgDefault: "edit",
                    }}
                    onOpen={go}
                    onNewPage={(parent) => void newPage(parent)}
                    iconOf={(p) => kindIcon(port.stored(p.id)?.kind)}
                    onMove={(to) => moveAndSay(to.id, to.parent, to.before)}
                    onTrash={(id) => void trashFromTree(id)}
                    onFolder={folders ? setFolder : undefined}
                    mayBeFolder={mayBeFolder}
                    sections={{
                      heading: column?.heading,
                      headingAdd:
                        column && t("frame.makeIn", { name: column.heading }),
                      menu: menu ?? EMPTY_MENU,
                      onMenu: changeMenu,
                      mayCreate: true,
                      onNewTop: () => void newPage(null),
                      onNewFolder: folders
                        ? (parent) => void newFolder(parent)
                        : undefined,
                      onRename: (id) => {
                        setMade(id);
                        go(id);
                      },
                    }}
                    onPickMove={(child) =>
                      openPalette(
                        (picked) => {
                          if (typeof picked === "string")
                            moveAndSay(child, picked, null);
                        },
                        {
                          allow: moveTargets(pages, child, (to) =>
                            canEdit((port.stored(to.id)?.role as Role) ?? null),
                          ),
                          top: () => moveAndSay(child, null, null),
                        },
                      )
                    }
                    onDuplicate={duplicateFromTree}
                    mayDuplicate={(p) => port.stored(p.id)?.kind !== "file"}
                    onFiles={(id, files, directory) => {
                      if (directory) setFailure(env.t("folder.noDirectories"));
                      sendToFolder(env, id, files);
                    }}
                  />
                  <SharedGroup
                    rows={shared.rows}
                    failure={shared.failure}
                    current={
                      current ?? (place.at === "shared" ? place.share : null)
                    }
                    open={(row) =>
                      row.node
                        ? go(row.node)
                        : move({ at: "shared", share: row.share })
                    }
                  />
                </>,
              )}
            </Listed>
          </InColumn>
          {!away && (
            <div
              // A page opened at a comment scrolls to that instead.
              ref={openAt ? undefined : pageScroll}
              className="flex min-h-0 flex-1 flex-col overflow-y-auto"
            >
              {notices?.damaged && (
                <p
                  role="alert"
                  className="truncate px-6 pt-2 text-xs text-danger"
                >
                  {t("cowork.damaged", { reason: notices.damaged })}
                </p>
              )}
              {(tree.failure ?? pins.failure) && (
                <p role="alert" className="px-6 pt-2 text-xs text-danger">
                  {t("cowork.readFailed", {
                    reason: tree.failure ?? pins.failure ?? "",
                  })}
                </p>
              )}
              {failure && (
                <p role="alert" className="px-6 pt-2 text-xs text-danger">
                  {failure}
                </p>
              )}
              {starting && skills.data && skillsCalls ? (
                <SkillsStart
                  port={skillsCalls}
                  org={space}
                  openPage={(id) => {
                    changed();
                    go(id);
                  }}
                />
              ) : place.at === "page" ? (
                <PageScreen
                  key={place.id}
                  notice={
                    skills.data &&
                    skillsCalls &&
                    skillOf(place.id) &&
                    pages[place.id] ? (
                      <SkillPageLine
                        port={skillsCalls}
                        org={space}
                        id={place.id}
                        pageVersion={pages[place.id].version ?? 0}
                      />
                    ) : undefined
                  }
                  cowork={cowork}
                  port={port}
                  id={place.id}
                  pages={pages}
                  owner={space === "" ? OWNER : ""}
                  people={people.data ?? []}
                  nodes={nodes}
                  pinned={favorites.includes(place.id)}
                  pin={(on) => setFavorite(place.id, on)}
                  go={show}
                  guard={(leave) => (leaving.current = leave)}
                  changed={changed}
                  trashed={sayTrashed}
                  pickPage={openPalette}
                  find={(under) =>
                    openPalette(() => undefined, {
                      under: (query) => port.searchUnder!(under, query),
                    })
                  }
                  move={(id, parent) => moveAndSay(id, parent, null)}
                  offerViews={offerViews}
                  gone={() =>
                    setPlace((now) => (now === left ? { at: "home" } : now))
                  }
                  focusTitle={made === place.id}
                  titleFocused={() => setMade(undefined)}
                  extras={MADE.map(([type, word, also]) => ({
                    id: type,
                    label: t(word),
                    also,
                    icon: kindIcon(type),
                    group: "slash.links" as const,
                    run: (link) => setAdding({ type, link }),
                  }))}
                  shared={setSharing}
                  openAt={openAt?.page === place.id ? openAt : undefined}
                  unread={unread?.page === place.id ? unread : undefined}
                  canvasImages={canvasImages}
                />
              ) : place.at === "shared" && core.sharedWithMe ? (
                <SharedPageScreen
                  key={place.share}
                  calls={core.sharedWithMe}
                  comments={core.comments}
                  replies={core.tasks}
                  share={place.share}
                  go={go}
                  gone={() => {
                    shared.refresh();
                    move({ at: "home" });
                  }}
                />
              ) : place.at === "trash" ? (
                <div className="flex flex-col gap-8 px-9 py-8">
                  <Trash
                    cowork={cowork}
                    port={port}
                    changed={() => {
                      // What the toast would undo may be undone here.
                      setGone(undefined);
                      changed();
                    }}
                  />
                  {otherTrash && (
                    <OtherTrash core={core} owner={owner} {...otherTrash} />
                  )}
                </div>
              ) : place.at === "files" ? (
                <FilesPane
                  pages={Object.values(pages)}
                  read={read}
                  people={people.data ?? []}
                  failed={!read && failure !== undefined}
                  again={changed}
                  open={(id) => go(id)}
                />
              ) : (
                <>
                  {home?.head}
                  {home?.list ?? (
                    <HomePane
                      port={port}
                      title={space === "" ? title : t("cowork.home")}
                      pages={Object.values(plain)}
                      read={read}
                      kindOf={(id) => port.stored(id)?.kind}
                      people={people.data ?? []}
                      ours={space !== ""}
                      failed={!read && failure !== undefined}
                      again={changed}
                      create={() => void newPage(null)}
                      open={(id) => go(id)}
                    />
                  )}
                </>
              )}
            </div>
          )}
          {asking && (
            <MoveAsk asking={asking} close={() => setAsking(undefined)} />
          )}
          <Palette
            pages={plain}
            open={!!palette}
            picking
            close={() => setPalette(undefined)}
            go={go}
            pick={(picked) => palette?.pick(picked)}
            commands={[]}
            under={palette?.under}
            allow={palette?.allow}
            top={palette?.top}
          />
          {adding && (
            <TypePicker
              into={holder?.name ?? title}
              depth={depthOf(into) + 1}
              defaultType={holder?.drawer?.defaultType || NodeType.NodeChatRoom}
              chosen={adding.type}
              create={async (type, name) => {
                await write(
                  cowork
                    .create({
                      parent: into,
                      name,
                      type,
                      body: null,
                      properties: {},
                      drawer: null,
                      schedule: null,
                      todo: null,
                    })
                    .then((made) => {
                      // Before the page is left, so the line is kept.
                      adding.link?.(made.id, made.name);
                      setAdding(undefined);
                      go(made.id);
                    }),
                );
              }}
              close={() => setAdding(undefined)}
            />
          )}
          {gone && (
            <Toast
              done={gone}
              undo={(id) => {
                setGone(undefined);
                void write(port.restorePage(id).then(() => go(id)));
              }}
              dismiss={() => setGone(undefined)}
            />
          )}
          {moved && (
            <Toast
              done={moved}
              undo={
                moved.back &&
                (() => {
                  setMoved(undefined);
                  moved.back!();
                })
              }
              dismiss={() => setMoved(undefined)}
            />
          )}
        </SkillsProvider>
      </CoworkProvider>
    ),
  });
}
