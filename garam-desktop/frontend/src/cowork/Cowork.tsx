import { CoworkProvider, type CoworkEnv } from "@garam/design/cowork/env/env";
import type { Word as CoworkWord } from "@garam/design/cowork/env/words";
import type { FilePort } from "@garam/design/cowork/files/port";
import { folderCommands } from "@garam/design/cowork/palette/folder-commands";
import {
  Palette,
  type PaletteCommand,
} from "@garam/design/cowork/palette/palette";
import {
  discard,
  dropAll,
  holdsAny,
  noteAll,
  keepAll,
  type Stranded,
  stranded,
} from "@garam/design/cowork/page/use-page";
import type { Page, Role } from "@garam/design/cowork/port/model";
import type { Named } from "@garam/design/cowork/port/port";
import { CoworkMenu } from "@garam/design/cowork/menu/cowork-menu";
import { PageTree } from "@garam/design/cowork/tree/page-tree";
import { EMPTY_MENU } from "@garam/design/cowork/tree/sections";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import {
  moveTargets,
  canEdit,
  childrenOf,
  countUnder,
  holdsFolder,
} from "@garam/design/cowork/tree/tree";
import { sendToFolder } from "@garam/design/cowork/files/folder-uploads";
import { useUploads } from "@garam/design/cowork/files/upload";
import { forgetUnsent } from "@garam/design/cowork/window/unsent";
import { SkillsProvider } from "@garam/design/skills/env";
import { SkillPageLine } from "@garam/design/skills/page-line";
import { SkillsStart } from "@garam/design/skills/start";
import {
  forgetHanded,
  onHand,
  takeHanded,
} from "@garam/design/hooks/use-handed";
import { forgetHeld, useHeldScroll } from "@garam/design/hooks/use-held";
import { cn } from "@garam/design/lib/class-names";
import { MenuEntry } from "@garam/design/menu/entry";
import { MenuProvider } from "@garam/design/menu/env";
import { Button } from "@garam/design/ui/button";
import { FolderIcon } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { useReturnable } from "../menu/places";
import type { CanvasImages } from "./canvasImages";
import {
  type CoworkCore,
  NodeType,
  type PageSharing,
  depthOf,
  type CoworkMenuState,
  type MoveEffect,
} from "../core/coworkCore";
import { drawnPerson } from "./drawnPerson";
import { Trash } from "./CoworkDesk";
import { skillsPort, useSkills, useSkillsEnv } from "../skills/skillsPort";
import { FilesPane, HomePane } from "./CoworkHomePane";
import { follows, type OfferViews, PageScreen } from "./CoworkPageScreen";
import { duplicatePage } from "./duplicatePage";
import { kindIcon, TypePicker } from "./CoworkPicker";
import {
  coworkPort,
  type Port,
  withoutFiles,
  withoutTasks,
} from "./coworkPort";
import { coworkDrafts } from "./coworkDrafts";
import { useLanguage, useT } from "../i18n";
import { InColumn } from "../menu/ListColumn";
import { RowsLoading } from "../components/Loading";
import type { Word } from "../messages.en";
import { codeOf, message } from "../lib/message";
import { Toast, type Undoable } from "../components/Toast";
import type { Core } from "../core/place";
import { useRead } from "../lib/useRead";
import type { UnreadComments } from "../core/comments";
import { useCommentEnv } from "./useCommentEnv";
import { useTaskEnv } from "./useTaskEnv";

type Place =
  | { at: "home" }
  | { at: "files" }
  | { at: "page"; id: string }
  | { at: "trash" };

// What a space's Cowork keeps while its screen is down: the port, which
// holds what was written and not yet kept, the place shown, opened again
// as the screen comes back, and the node last opened from outside.
interface Kept {
  // Whose it is, empty for the person's own space, which is this PC's
  // and no account's.
  account: string;
  port: Port;
  // One for the space's life: the uploads under way are kept by it.
  files?: FilePort;
  place: Place;
  opened?: CoworkOpening;
  // The person as the space names them, and the titles its lines name
  // pages by.
  viewer: string;
  pages: Record<string, Page>;
}

const kept = new WeakMap<CoworkCore, Map<string, Kept>>();
// The name the place shown in a space goes to the next window under.
const placeOf = (key: string) => `cowork.place ${key}`;
const keptOn = (core: CoworkCore) => {
  let spaces = kept.get(core);
  if (!spaces) kept.set(core, (spaces = new Map()));
  return spaces;
};

// What `account` left in `space`: an organization's is one account's and
// no other's.
const keptFor = (core: CoworkCore, space: string, account: string): Kept => {
  const spaces = keptOn(core);
  const key = space === "" ? "" : `${account}\n${space}`;
  const found = spaces.get(key);
  if (found) return found;
  const made: Kept = {
    account: space === "" ? "" : account,
    port: coworkPort(
      core.coworkSpace(space),
      space,
      () => made.viewer,
      (id) => made.pages[id]?.title ?? "",
      space === "" ? "" : account,
    ),
    files: core.files?.(space),
    place: takeHanded<Place>(placeOf(key)) ?? { at: "home" },
    viewer: "",
    pages: {},
  };
  spaces.set(key, made);
  if (core.writings)
    made.port.drafts = coworkDrafts(core.writings, space, made.account);
  onHand(placeOf(key), () => made.place);
  return made;
};

// The port the shared screens read a space through: the one its Cowork
// screen keeps.
export const portFor = (core: CoworkCore, space: string, account: string) =>
  keptFor(core, space, space === "" ? "" : account).port;

// How long to wait to be told who is signed in.
const ACCOUNT_WAIT = 3000;

// Who is signed in as the core says now, undefined where it cannot say.
export const accountNow = (core: Pick<Core, "me">) =>
  Promise.race([
    core.me().then(
      (person) => person.id,
      () => undefined,
    ),
    new Promise<undefined>((done) => setTimeout(done, ACCOUNT_WAIT)),
  ]);

// Writes what the person's own space holds unkept, and says whether all
// of it is kept now.
export const keepOwnCowork = async (core: CoworkCore) => {
  const own = keptOn(core).get("");
  return own ? keepAll(own.port) : true;
};

// Whether an organization's Cowork holds writing that is not kept.
export const organizationsHold = (core: CoworkCore) =>
  [...keptOn(core).values()].some(
    (one) => one.account !== "" && holdsAny(one.port),
  );

// Writes what Cowork still holds unkept of `account`, and of the
// person's own space unless only the organizations' are asked for, and
// says whether all of it is kept. Another account's is never written
// under this one; while nobody can say who is signed in, what an
// organization's holds counts as unkept.
export const keepCowork = async (
  core: CoworkCore,
  account: string | undefined,
  organizationsOnly = false,
) =>
  (
    await Promise.all(
      [...keptOn(core).values()].map((one) => {
        if (one.account === "") return organizationsOnly || keepAll(one.port);
        if (account === undefined) return !holdsAny(one.port);
        return one.account !== account || keepAll(one.port);
      }),
    )
  ).every(Boolean);

// Has the store of unsaved writing take what `keepCowork` could not
// write, and says whether it holds all of it: the next run of the app
// shows it again. While nobody can say who is signed in, each
// organization's is taken for the account its store is of.
export const noteCowork = async (
  core: CoworkCore,
  account: string | undefined,
) =>
  (
    await Promise.all(
      [...keptOn(core).values()]
        .filter(
          (one) =>
            one.account === "" ||
            account === undefined ||
            one.account === account,
        )
        .map((one) => !holdsAny(one.port) || noteAll(one.port)),
    )
  ).every(Boolean);

// Writing that no later try will keep, for the person to copy.
export interface Written extends Stranded {
  key: string;
  discard: () => void;
}

export const strandedCowork = (
  core: CoworkCore,
  account: string | undefined,
  organizationsOnly = false,
): Written[] =>
  [...keptOn(core)].flatMap(([key, one]) =>
    (one.account === "" ? !organizationsOnly : one.account === account)
      ? stranded(one.port).map((found) => ({
          ...found,
          key: `${key}\n${found.id}`,
          discard: () => discard(one.port, found.id),
        }))
      : [],
  );

// Forgets what the organizations' Cowork holds: nobody is signed in to
// write it.
export const dropCowork = (core: CoworkCore) => {
  // What was typed and not sent is held by the shared screens and kept
  // on this PC by the core. One the core could not forget is shown to
  // nobody else: it is kept by the account that wrote it.
  forgetUnsent();
  forgetHeld();
  forgetHanded();
  void core.tasks?.forgetUnsent().catch(() => undefined);
  for (const [key, one] of keptOn(core))
    if (one.account !== "") {
      dropAll(one.port);
      keptOn(core).delete(key);
    }
};

// The person's own space is theirs: the core names its owner.
const OWNER = "owner";

type CoworkProps = Omit<Parameters<typeof SpaceCowork>[0], "owner"> & {
  // The signed-in account, absent until the core says who it is.
  account?: string;
  // Why the core could not say, and asks it again.
  accountFailure?: string;
  readAccount?: () => void;
};

export type CoworkOpening =
  | { id: string; comment?: string }
  | {
      ask:
        | "home"
        | "trash"
        | "page"
        | "top"
        | "folder"
        | NodeType.NodeChatRoom
        | NodeType.NodeSchedule
        | NodeType.NodeCanvas;
    };

// What the / menu makes besides pages and blocks.
const MADE = [
  [NodeType.NodeChatRoom, "cowork.newRoom", "chat room 채팅 방"],
  [NodeType.NodeSchedule, "cowork.newSchedule", "schedule event 일정"],
  [NodeType.NodeCanvas, "cowork.newCanvas", "canvas draw 캔버스 그림"],
] as const;

// A space's Cowork. An organization's waits until it is known whose it
// is, so that nothing one account left is shown to another.
export function Cowork({
  account,
  accountFailure,
  readAccount,
  ...props
}: CoworkProps) {
  const t = useT();
  if (props.space && !account)
    return accountFailure ? (
      <div className="flex flex-col items-start gap-3 p-6">
        <p role="alert" className="text-sm text-muted-foreground">
          {accountFailure}
        </p>
        <Button onClick={readAccount}>{t("shell.tryAgain")}</Button>
      </div>
    ) : (
      <RowsLoading />
    );
  const owner = props.space ? account! : "";
  if (!props.space) return <OwnCowork {...props} />;
  return <SpaceCowork key={owner} owner={owner} {...props} />;
}

// The person's own Cowork, drawn only once its key is had: without it
// nothing is read or written (ADR-0385), so it says so and asks again.
function OwnCowork(props: Parameters<typeof SpaceCowork>[0]) {
  const t = useT();
  const { core, space } = props;
  const cowork = useMemo(() => core.coworkSpace(space), [core, space]);
  const read = useCallback(() => cowork.pages.notices(), [cowork]);
  const notices = useRead(read);
  const [asking, setAsking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const unlock = () => {
    setAsking(true);
    setFailure(undefined);
    cowork.pages
      .unlock()
      .catch((error: unknown) =>
        // The line above already asks for the keyring: this says that
        // asking did not open it.
        setFailure(
          codeOf(error)?.code === "cowork.locked"
            ? t("cowork.stillLocked")
            : message(error, t),
        ),
      )
      .finally(() => {
        notices.refresh();
        setAsking(false);
      });
  };
  const locked = notices.data?.locked;
  // The core opens it by itself once the keyring is unlocked outside
  // this screen.
  const { refresh } = notices;
  useEffect(() => {
    if (!locked) return;
    const stop = cowork.pages.watch("", refresh);
    // It may have been unlocked before anything was listening.
    refresh();
    return stop;
  }, [cowork, locked, refresh]);
  if (!notices.data && !notices.failure) return <RowsLoading />;
  if (!locked) return <SpaceCowork {...props} />;
  return (
    <div className="flex flex-col items-start gap-3 p-6">
      <p role="alert" className="text-sm text-muted-foreground">
        {failure ?? t(`error.${locked}` as Word)}
      </p>
      <Button disabled={asking} onClick={unlock}>
        {t("cowork.unlock")}
      </Button>
    </div>
  );
}

// The shared screens (ADR-0370) over the core's bindings, with the
// desktop's own parts beside them.
function SpaceCowork({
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
}: {
  offerViews?: OfferViews;
  // Offers the palette what Cowork does beside its own commands.
  offerCommands?: (commands?: PaletteCommand[]) => void;
  // The tree stands in Cowork's own menu, which names it already.
  inMenu?: boolean;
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
  const { spoken } = useLanguage();
  const cowork = useMemo(() => core.coworkSpace(space), [core, space]);
  const people = useRead(cowork.people);
  const viewer =
    space === ""
      ? OWNER
      : ((people.data ?? []).find((one) => one.you)?.id ?? "");
  const own = keptFor(core, space, owner);
  own.viewer = viewer || own.viewer;
  const [pages, setPages] = useState(own.pages);
  own.pages = pages;
  // Whether the pages were read, here or before the screen was left.
  const [read, setRead] = useState(() => Object.keys(own.pages).length > 0);
  const port = own.port;
  const tree = useRead(cowork.tree);
  const pins = useRead(cowork.pins);
  // How the person's menu stands, absent until read: a change made
  // before that would replace a list not seen.
  const [menu, setMenu] = useState<CoworkMenuState>();
  const [asking, setAsking] = useState<{
    about: string;
    move: () => void;
  }>();
  const readNotices = useCallback(() => cowork.pages.notices(), [cowork]);
  const notices = useRead(readNotices).data;
  const [place, setPlace] = useState<Place>(() => own.place);
  own.place = place;
  // Where the screen was left, forgotten if that page is there no more.
  const [left] = useState(() => own.place);
  const treeScroll = useHeldScroll({ org: space, screen: "coworkTree" });
  const pageScroll = useHeldScroll({
    org: space,
    screen: "cowork",
    id: place.at === "page" ? place.id : place.at,
  });
  const [failure, setFailure] = useState<string>();
  // The choice of a page to link, while it is being made.
  const [palette, setPalette] = useState<{
    pick: (picked: string | { title: string }) => void;
    allow?: (page: Page) => boolean;
    top?: () => void;
    under?: (query: string) => Promise<Named[]>;
  }>();
  // What a move changed, and how to take it back where it can be.
  const [moved, setMoved] = useState<{
    name: string;
    says: string;
    icon?: Undoable["icon"];
    back?: () => void;
  }>();
  // The page just made, whose title takes the focus.
  const [made, setMade] = useState<string>();
  // Whether the space keeps folders: nothing that makes one is drawn
  // until it is known to.
  const [folders, setFolders] = useState(false);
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
  const [adding, setAdding] = useState<{ type?: NodeType }>();
  const [gone, setGone] = useState<Undoable>();
  const [sharing, setSharing] = useState<PageSharing>();

  // The reads of the tree sent so far: an earlier one that answers late
  // would put a page back where it was.
  const loads = useRef(0);
  const load = useCallback(() => {
    const sent = ++loads.current;
    port.all().then(
      (list) => {
        if (sent !== loads.current) return;
        setPages(Object.fromEntries(list.map((p) => [p.id, p])));
        setRead(true);
        setFolders(port.folders());
      },
      (error: unknown) => {
        if (sent !== loads.current) return;
        setFolders(false);
        setFailure(t("cowork.readFailed", { reason: message(error, t) }));
      },
    );
  }, [port]);
  const changed = () => {
    load();
    tree.refresh();
    pins.refresh();
  };
  useEffect(load, [load]);
  const readMenu = useCallback(
    () =>
      cowork.pages
        .menu()
        .then(setMenu, (error: unknown) =>
          setFailure(t("cowork.readFailed", { reason: message(error, t) })),
        ),
    [cowork],
  );
  useEffect(() => void readMenu(), [readMenu]);
  const changeMenu = (change: Partial<CoworkMenuState>) => {
    if (!menu) return;
    setMenu({ ...menu, ...change });
    cowork.pages.changeMenu(change).catch((error: unknown) => {
      setFailure(t("cowork.writeFailed", { reason: message(error, t) }));
      void readMenu();
    });
  };
  // An organization's favorites are the person's preferences there,
  // the pins of this PC until they have made their own.
  const favorites =
    (space === "" ? undefined : menu?.favorites) ?? pins.data ?? [];
  const setFavorite = (id: string, on: boolean) => {
    if (space === "") return void write(on ? cowork.pin(id) : cowork.unpin(id));
    const rest = favorites.filter((one) => one !== id);
    changeMenu({ favorites: on ? [...rest, id] : rest });
  };
  // A file sent into a folder is a new page, and the folder may not be
  // the one open. The pages are read once, when nothing is on its way
  // any more: a finished file keeps its line until the order of its
  // batch is mended.
  const sending = useUploads(keptFor(core, space, owner).files).some(
    (s) => s.folder && s.state !== "failed" && s.state !== "cancelFailed",
  );
  const sent = useRef(sending);
  useEffect(() => {
    if (sent.current && !sending) changed();
    sent.current = sending;
  });
  // The person's own Cowork says when a bot or another screen writes it.
  useEffect(
    () =>
      cowork.storage === "pc" ? cowork.pages.watch("", changed) : undefined,
    [cowork, load],
  );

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
  useReturnable("cowork.place", place, move);
  const show = (id: string | null) => {
    setStarting(false);
    setPlace(id ? { at: "page", id } : { at: "home" });
  };
  // The comment the page is opened at.
  const [openAt, setOpenAt] = useState<{ page: string; comment: string }>();
  const go = (id: string | null, comment?: string) => {
    setOpenAt(id && comment ? { page: id, comment } : undefined);
    move(id ? { at: "page", id } : { at: "home" });
  };
  useEffect(() => {
    if (!opening || own.opened === opening) return;
    own.opened = opening;
    if ("id" in opening) return go(opening.id, opening.comment);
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
      default:
        setAdding({ type: opening.ask });
    }
  }, [opening]);

  const write = (work: Promise<unknown>) => {
    setFailure(undefined);
    return work.then(changed, (error: unknown) =>
      setFailure(t("cowork.writeFailed", { reason: message(error, t) })),
    );
  };
  const newPage = (parent: string | null) =>
    write(
      port
        .createPage(parent, follows(pages, parent, "", null) || undefined)
        .then((page) => {
          setMade(page.id);
          go(page.id);
        }),
    );
  const openPalette = (
    pick: (picked: string | { title: string }) => void,
    narrow?: Omit<NonNullable<typeof palette>, "pick">,
  ) => setPalette({ pick, ...narrow });

  // The person's own space has no server to ask what a move changes, so
  // it is read off the shares here. The grants a place goes by are its
  // own, or the nearest above it that has any.
  const reach = async (at: string | null) => {
    for (let id = at; id; id = pages[id]?.parent ?? null) {
      const grants = await port.listShares(id);
      if (grants.length)
        return JSON.stringify(grants.map((g) => [g.who, g.role]).sort());
    }
    return "[]";
  };
  // Grants of its own go with a page, and where the grants cannot be
  // read nothing is said.
  const reaches = async (
    id: string,
    from: string | null,
    to: string | null,
  ) => {
    try {
      // The nearest page above that would narrow it where it goes.
      const narrowing = async (at: string | null) => {
        if (!at) return undefined;
        const sharing = await cowork.sharing(at);
        return sharing.listedOnly ? at : sharing.listedAbove;
      };
      const before = (await cowork.sharing(id)).listedAbove;
      if ((before || undefined) !== ((await narrowing(to)) || undefined))
        return true;
      if ((await port.listShares(id)).length) return false;
      return (await reach(from)) !== (await reach(to));
    } catch {
      return false;
    }
  };
  const moveAndSay = (
    id: string,
    parent: string | null,
    before: string | null,
  ) => {
    const from = pages[id]?.parent ?? null;
    const row = childrenOf(pages, from);
    const was = row[row.findIndex((p) => p.id === id) - 1]?.id;
    const after = follows(pages, parent, id, before) || undefined;
    const words = {
      name: pages[id]?.title || t("cowork.untitled"),
      place: parent ? pages[parent]?.title || t("cowork.untitled") : title,
    };
    const make = (confirmed?: string, changesAccess?: boolean) =>
      void write(
        port.movePage(id, parent, after, confirmed).then(() => {
          if (from === parent) return;
          setGone(undefined);
          // Only who manages the page is sure to be let back.
          const back = !changesAccess || port.stored(id)?.role === "manage";
          setMoved({
            name: id,
            icon: "move",
            says: [t("cowork.movedTo", words), !back && env.t("moved.manager")]
              .filter(Boolean)
              .join(" "),
            back: back
              ? () =>
                  void write(
                    cowork.pages
                      .previewMove(id, from ?? "", was ?? "")
                      .then((effect) =>
                        port.movePage(id, from, was, effect.stamp),
                      ),
                  )
              : undefined,
          });
        }),
      );
    // Nothing changes of who reaches a page reordered where it is.
    if (from === parent) return make();
    // Asked once, as the move is made (ADR-0439 decision 12).
    const preview =
      space === ""
        ? reaches(id, from, parent).then((changesAccess): MoveEffect => ({
            changesAccess,
          }))
        : cowork.pages.previewMove(id, parent ?? "", after ?? "");
    preview.then(
      (effect) => {
        if (!effect.changesAccess && !effect.unknown) return make();
        setAsking({
          about: t(
            effect.unknown ? "cowork.moveAskMaybe" : "cowork.moveAskAbout",
            words,
          ),
          move: () => make(effect.stamp, true),
        });
      },
      (error: unknown) =>
        setFailure(t("cowork.writeFailed", { reason: message(error, t) })),
    );
  };
  // A server that knows no folders leaves a page behind, and is said
  // so.
  const folderRefused = (error: unknown) => {
    if ((error as { code?: string }).code !== "cowork.folder_unknown")
      throw error;
    changed();
    setFailure(t("cowork.noFolders"));
  };
  const newFolder = (parent: string | null = null) => {
    const last = childrenOf(pages, parent).at(-1)?.id;
    return write(
      port.createPage(parent, last, { folder: true }).then((page) => {
        setMade(page.id);
        go(page.id);
      }, folderRefused),
    );
  };

  const nodes = tree.data ?? [];
  const current = place.at === "page" ? place.id : null;
  // What the core marks: a page of that kind, not a file, a room or a
  // canvas, and no to-do or schedule (ADR-0410).
  const mayBeFolder = (p: Page) =>
    port.stored(p.id)?.kind === "page" &&
    !["assignee", "status", "accountable", "when"].some((id) => id in p.values);
  // The palette runs what the tree's button and a row's menu do
  // (ADR-0388 decision 3): the open page's mark where this person may
  // change it and it is not in the trash.
  const shown = current ? pages[current] : undefined;
  const marked =
    shown &&
    !shown.trashed &&
    (shown.folder ||
      (holdsFolder(pages, shown.parent) && mayBeFolder(shown))) &&
    canEdit((port.stored(shown.id)?.role as Role) ?? null)
      ? shown
      : null;
  const drawn = useRef({ newFolder, pages });
  drawn.current = { newFolder, pages };
  useEffect(() => {
    if (!folders) return;
    offerCommands?.(
      folderCommands(
        (word, vars) => t(`cowork.ui.${word}` as Word, vars),
        marked,
        {
          newFolder: () => void drawn.current.newFolder(),
          setFolder: (id, on) =>
            port.setFolder &&
            void write(port.setFolder(id, on).catch(folderRefused)),
        },
      ),
    );
    return () => offerCommands?.();
  }, [folders, marked?.id, marked?.folder, marked?.parent, offerCommands, t]);
  const currentNode = nodes.find((n) => n.id === current);
  const pinned = favorites.flatMap((id) => (pages[id] ? [pages[id]] : []));
  // Said as a page goes to the trash, with the way back and how many
  // pages inside went with it.
  const sayTrashed = (id: string, title: string) => {
    const count = countUnder(pages, id);
    const name = title || t("cowork.untitled");
    setMoved(undefined);
    setGone({
      name: id,
      icon: "trash",
      says: count
        ? count === 1
          ? t("cowork.movedToTrashWithOne", { name })
          : t("cowork.movedToTrashWith", { name, count: String(count) })
        : t("cowork.movedToTrash", { name }),
    });
  };
  // From the tree: a page that would not open goes from here too.
  const trashFromTree = (id: string) => {
    const parent = pages[id]?.parent ?? null;
    let at = current;
    while (at && at !== id) at = pages[at]?.parent ?? null;
    return write(
      port.trashPage(id).then(() => {
        sayTrashed(id, pages[id]?.title ?? "");
        // The page open went with it.
        if (at === id) go(parent);
      }),
    );
  };
  // The open page's words are kept first, so the copy has them.
  const duplicateFromTree = (id: string) => {
    const copy = () =>
      void write(
        duplicatePage(port, cowork, id, (name) =>
          t("cowork.copyOf", { name }),
        ).then(go),
      );
    if (id === current && leaving.current) void leaving.current(copy);
    else copy();
  };
  // The tree and the choice of a page to link leave out tasks and what
  // is under them.
  const plain = Object.fromEntries(
    withoutFiles(withoutTasks(Object.values(pages))).map((p) => [p.id, p]),
  );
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
    const open = () => setStarting(true);
    if (leaving.current) void leaving.current(open);
    else open();
  };
  // The node TypePicker makes a room, a schedule or a to-do in.
  const into = currentNode?.path ?? "";

  // Whom a page may name: the space's people and bots, and those the
  // open page may be shared with.
  const named = new Map(
    (people.data ?? []).map((one) => [one.id, drawnPerson(one)]),
  );
  for (const r of sharing?.recipients ?? [])
    if (!named.has(r.id))
      named.set(r.id, {
        id: r.id,
        name: r.org ? `${r.name} (${r.org})` : r.name,
        bot: r.bot,
      });
  // One port for the space's life: the shared screens read it again as
  // it changes.
  const open = useRef<(page: string) => void>(() => {});
  open.current = go;
  const tasks = useTaskEnv(core, space, open, port);
  const openComment = useRef<(page: string, comment: string) => void>(() => {});
  openComment.current = go;
  // What the open page's list of comments left out.
  const [unread, setUnread] = useState<UnreadComments & { page: string }>();
  const unreadComments = useRef<(page: string, unread: UnreadComments) => void>(
    () => {},
  );
  unreadComments.current = (page, left) => setUnread({ page, ...left });
  const comments = useCommentEnv(
    core,
    space,
    openComment,
    port.roleOn!,
    unreadComments,
  );
  const env: CoworkEnv = {
    // Only what a browser or a mail program takes leaves the app.
    openExternal: (url) => {
      if (/^(https?|mailto):/i.test(url)) openLink(url);
    },
    t: (word: CoworkWord, vars) => {
      // A page of one's own that nobody is shared with reaches no
      // "everyone": there is only its owner.
      if (space === "" && word === "share.everyone") return t("cowork.onlyYou");
      if (space === "" && word === "share.everyonePlus")
        return t("cowork.youAnd", vars);
      return t(`cowork.ui.${word}` as Word, vars);
    },
    lang: spoken,
    viewer,
    // What is typed and not sent is kept by these two.
    signedIn: { person: owner || OWNER, org: space },
    tasks,
    comments,
    files: keptFor(core, space, owner).files,
    people: [...named.values()],
    // They are read whole or not at all, and the person is among them.
    everyMember: space !== "" && (people.data ?? []).some((one) => one.you),
    teams: [],
    find: port,
    titleOf: (id) => pages[id]?.title,
    omit: ["canvas"],
    // A copy of a personal page is shared to comment or edit alone; an
    // organization's page takes all four roles.
    ...(space === "" && { shareRoles: ["comment", "edit"] }),
  };

  // An organization's tree stands in Cowork's own menu; the person's
  // documents keep theirs under the menu's row.
  const listed = (tree: React.ReactNode) =>
    space === "" ? (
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

  return (
    <CoworkProvider env={env}>
      <SkillsProvider env={skillsEnv}>
        <InColumn>
          <Listed
            ref={treeScroll}
            aria-label={inMenu ? undefined : title}
            className={cn(
              "flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto",
              // Out to the column's edges: a tree row under a menu's
              // row starts where the menu's own rows do.
              space === "" && "-ml-4",
            )}
          >
            {space === "" && pinned.length > 0 && (
              <MenuProvider env={menuEnv}>
                <section aria-label={t("cowork.pinned")}>
                  <p
                    aria-hidden
                    className="mt-3 flex min-h-8 items-center px-3 text-xs font-[550] text-muted-foreground select-none"
                  >
                    {t("cowork.pinned")}
                  </p>
                  <ul className="flex flex-col">
                    {pinned.map((p) => (
                      <MenuEntry
                        key={p.id}
                        icon={kindIcon(port.stored(p.id)?.kind)}
                        label={p.title || t("cowork.untitled")}
                        onSelect={() => go(p.id)}
                        page
                      />
                    ))}
                  </ul>
                </section>
              </MenuProvider>
            )}
            {listed(
              <PageTree
                pages={plain}
                current={starting ? null : current}
                skills={
                  skills.data && { current: starting, onOpen: startSkills }
                }
                roleOn={(p) => (port.stored(p.id)?.role as never) ?? null}
                rules={{ owner: space === "" ? OWNER : "", orgDefault: "edit" }}
                onOpen={go}
                onNewPage={(parent) => void newPage(parent)}
                iconOf={(p) => kindIcon(port.stored(p.id)?.kind)}
                onMove={(to) => moveAndSay(to.id, to.parent, to.before)}
                onTrash={(id) => void trashFromTree(id)}
                onFolder={
                  folders
                    ? (id, on) =>
                        port.setFolder &&
                        void write(port.setFolder(id, on).catch(folderRefused))
                    : undefined
                }
                mayBeFolder={mayBeFolder}
                sections={{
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
              />,
            )}
          </Listed>
        </InColumn>
        <div
          // A page opened at a comment scrolls to that instead.
          ref={openAt ? undefined : pageScroll}
          className="flex min-h-0 flex-1 flex-col overflow-y-auto"
        >
          {notices?.damaged && (
            <p role="alert" className="truncate px-6 pt-2 text-xs text-danger">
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
                run: () => setAdding({ type }),
              }))}
              shared={setSharing}
              openAt={openAt?.page === place.id ? openAt : undefined}
              unread={unread?.page === place.id ? unread : undefined}
              canvasImages={canvasImages}
            />
          ) : place.at === "trash" ? (
            <div className="px-9 py-8">
              <Trash
                cowork={cowork}
                port={port}
                changed={() => {
                  // What the toast would undo may be undone here.
                  setGone(undefined);
                  changed();
                }}
              />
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
        </div>
        {asking && (
          <AlertDialog open onOpenChange={(on) => !on && setAsking(undefined)}>
            <AlertDialogContent>
              <AlertDialogHeader>
                <AlertDialogTitle>{t("cowork.moveAsk")}</AlertDialogTitle>
                <AlertDialogDescription>{asking.about}</AlertDialogDescription>
              </AlertDialogHeader>
              <AlertDialogFooter>
                <AlertDialogCancel>{t("cowork.cancel")}</AlertDialogCancel>
                <AlertDialogAction onClick={asking.move}>
                  {t("cowork.moveYes")}
                </AlertDialogAction>
              </AlertDialogFooter>
            </AlertDialogContent>
          </AlertDialog>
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
            into={currentNode?.name ?? title}
            depth={depthOf(into) + 1}
            defaultType={
              currentNode?.drawer?.defaultType || NodeType.NodeChatRoom
            }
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
  );
}
