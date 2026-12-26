import type { useT } from "../env/env";
import type { Role } from "../port/model";
import type { TreeMove } from "./page-tree";

// What is said after a move, and whether it offers the way back
// (ADR-0388 decision 9); null where there is nothing to say. `place`
// names the page whose access the moved one now follows, or the
// organization at the top. Only whoever manages the page is sure to be
// let back, so anyone else is told a manager can move it.
export function movedNotice(
  t: ReturnType<typeof useT>["t"],
  move: Pick<TreeMove, "changesAccess" | "folderNested">,
  role: Role | null,
  place: string,
): { text: string; undo: boolean } | null {
  if (!move.changesAccess && !move.folderNested) return null;
  const undo = !move.changesAccess || role === "manage";
  const said = [
    move.changesAccess && t("moved.access", { place }),
    move.folderNested && t("moved.nested"),
    !undo && t("moved.manager"),
  ];
  return { text: said.filter(Boolean).join(". "), undo };
}
