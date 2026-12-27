import { fromMarkdown } from "@garam/design/cowork/editor/markdown";
import type { PageActions } from "@garam/design/cowork/page/page-view";
import { NotSaved, type usePage } from "@garam/design/cowork/page/use-page";
import type { Page } from "@garam/design/cowork/port/model";
import { holdsFolder } from "@garam/design/cowork/tree/tree";

import type { CoworkSpace, Sheet } from "../core/coworkCore";
import type { useT } from "../i18n";
import { message } from "../lib/message";
import type { Port } from "./coworkPort";
import { nothingIn } from "./nothingIn";

// What makes something of the open page: a template saved of it, one put
// on it, and the pages or files it starts to hold.
export function pageStarts({
  cowork,
  port,
  id,
  p,
  all,
  page,
  parent,
  stored,
  narrowed,
  changed,
  open,
  write,
  quietly,
  setTemplated,
  t,
}: {
  cowork: CoworkSpace;
  port: Port;
  id: string;
  p: ReturnType<typeof usePage>;
  all: Record<string, Page>;
  page: Page;
  parent: string | null;
  stored: ReturnType<Port["stored"]>;
  // Whether the page is shared with fewer, or more, than what is above.
  narrowed: boolean;
  changed: () => void;
  open: (to: string | null) => void;
  write: <T>(work: Promise<T>) => Promise<T>;
  quietly: (work: Promise<unknown>) => void;
  // Keeps which page was last saved as a template.
  setTemplated: (id: string | undefined) => void;
  t: ReturnType<typeof useT>;
}) {
  // The page above may keep a template for the pages there, which is
  // offered beside the saved ones (ADR-0436 decision 6).
  const template = parent ? port.stored(parent)?.sheet?.template : undefined;
  // Runs what has the server copy this page, once all that was typed is
  // kept, so the copy holds it.
  const copied = async <T>(copy: () => Promise<T>): Promise<T> => {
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
  const applyTemplate: PageActions["applyTemplate"] = (of) => {
    if (of === parent) {
      if (template) p.setBlocks(fromMarkdown(template, port.viewer()));
      return;
    }
    // A page of its own is made from the template, in one write that
    // tells nobody it names. The blank one it was picked on goes where
    // nothing at all is in it; the new one opens whether or not it did.
    const titled = p.page?.title.trim();
    quietly(
      write(port.startTemplate(of, parent, id)).then(async (made) => {
        if (!narrowed && !titled && (await nothingIn(port, id)))
          await write(port.trashPage(id)).catch(() => undefined);
        open(made.id);
      }),
    );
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
  return {
    template,
    copied,
    saveTemplate,
    applyTemplate,
    gather,
    folderable,
    toFolder,
  };
}
