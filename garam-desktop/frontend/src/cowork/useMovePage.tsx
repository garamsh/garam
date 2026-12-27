import type { Page } from "@garam/design/cowork/port/model";
import { childrenOf } from "@garam/design/cowork/tree/tree";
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
import { useState } from "react";

import type { CoworkCore, MoveEffect } from "../core/coworkCore";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Undoable } from "../components/Toast";
import { follows } from "./CoworkPageScreen";
import type { Port } from "./coworkPort";

// A move of a page, which is asked about first where it changes who
// reaches the page, and said with the way back after.
export function useMovePage({
  cowork,
  port,
  pages,
  space,
  title,
  write,
  setFailure,
  clearGone,
}: {
  cowork: ReturnType<CoworkCore["coworkSpace"]>;
  port: Port;
  pages: Record<string, Page>;
  // The organization's id, empty for the person's own space.
  space: string;
  // The space's name.
  title: string;
  write: (work: Promise<unknown>) => unknown;
  setFailure: (failure: string) => void;
  // Puts away what was said of a page in the trash.
  clearGone: () => void;
}) {
  const t = useT();
  const [asking, setAsking] = useState<{
    about: string;
    move: () => void;
  }>();
  // What a move changed, and how to take it back where it can be.
  const [moved, setMoved] = useState<{
    name: string;
    says: string;
    icon?: Undoable["icon"];
    back?: () => void;
  }>();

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
          clearGone();
          // Only who manages the page is sure to be let back.
          const back = !changesAccess || port.stored(id)?.role === "manage";
          setMoved({
            name: id,
            icon: "move",
            says: [
              t("cowork.movedTo", words),
              !back && t("cowork.ui.moved.manager"),
            ]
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
  return { moveAndSay, asking, setAsking, moved, setMoved };
}

export function MoveAsk({
  asking,
  close,
}: {
  asking: { about: string; move: () => void };
  close: () => void;
}) {
  const t = useT();
  return (
    <AlertDialog open onOpenChange={(on) => !on && close()}>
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
  );
}
