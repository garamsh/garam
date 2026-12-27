import type { PaletteCommand } from "@garam/design/cowork/palette/palette";
import { folderCommands } from "@garam/design/cowork/palette/folder-commands";
import type { Page, Role } from "@garam/design/cowork/port/model";
import {
  canEdit,
  childrenOf,
  countUnder,
  holdsFolder,
} from "@garam/design/cowork/tree/tree";
import { useEffect, useRef, type RefObject } from "react";

import type { CoworkCore } from "../core/coworkCore";
import { useT } from "../i18n";
import type { Word } from "../messages.en";
import type { Undoable } from "../components/Toast";
import { follows } from "./CoworkPageScreen";
import type { Port } from "./coworkPort";
import { duplicatePage } from "./duplicatePage";

// What the tree and the palette do to a page: make one, mark it a
// folder, copy it and put it in the trash.
export function usePageActions({
  cowork,
  port,
  pages,
  current,
  folders,
  offerCommands,
  leaving,
  go,
  write,
  changed,
  setFailure,
  setMade,
  setGone,
  clearMoved,
}: {
  cowork: ReturnType<CoworkCore["coworkSpace"]>;
  port: Port;
  pages: Record<string, Page>;
  // The page open.
  current: string | null;
  // Whether the space keeps folders.
  folders: boolean;
  offerCommands?: (commands?: PaletteCommand[]) => void;
  // How the open page is left.
  leaving: RefObject<((go: () => void) => unknown) | undefined>;
  go: (id: string | null) => void;
  write: (work: Promise<unknown>) => Promise<unknown>;
  changed: () => void;
  setFailure: (failure: string) => void;
  // The page just made, whose title takes the focus.
  setMade: (id: string) => void;
  setGone: (gone: Undoable) => void;
  clearMoved: () => void;
}) {
  const t = useT();
  const newPage = (parent: string | null) =>
    write(
      port
        .createPage(parent, follows(pages, parent, "", null) || undefined)
        .then((page) => {
          setMade(page.id);
          go(page.id);
        }),
    );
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
  const setFolder = (id: string, on: boolean) =>
    port.setFolder && void write(port.setFolder(id, on).catch(folderRefused));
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
          setFolder,
        },
      ),
    );
    return () => offerCommands?.();
  }, [folders, marked?.id, marked?.folder, marked?.parent, offerCommands, t]);
  // Said as a page goes to the trash, with the way back and how many
  // pages inside went with it.
  const sayTrashed = (id: string, title: string) => {
    const count = countUnder(pages, id);
    const name = title || t("cowork.untitled");
    clearMoved();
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
  return {
    newPage,
    newFolder,
    setFolder,
    mayBeFolder,
    sayTrashed,
    trashFromTree,
    duplicateFromTree,
  };
}
