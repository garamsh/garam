import type { Reference } from "@garam/design/lib/references";
import { ReferenceChip } from "@garam/design/components/reference-text";
import type {
  ReferenceLabels,
  ReferencePage,
} from "@garam/design/components/reference-textarea";
import { useCallback } from "react";

import { TYPE_ICONS } from "./CoworkTree";
import {
  type CoworkNode,
  type CoworkSpace,
  NodeType,
  type Person,
  TRASH,
} from "./cowork";
import { useT } from "./i18n";
import { useRead } from "./useRead";

// What a space's editors refer to (ADR-0298): `#` offers the tree's
// pages, every node but a drawer, and `@` the space's people and bots;
// a reference is drawn as a chip that opens its page.

// The pages `#` offers, from the space's tree, but for except.
export const pagesOf = (
  nodes: CoworkNode[],
  except?: string,
): ReferencePage[] =>
  nodes
    .filter(
      (n) =>
        n.type !== NodeType.NodeDrawer &&
        n.id !== except &&
        n.path !== TRASH &&
        !n.path.startsWith(`${TRASH}/`),
    )
    .map((n) => {
      const Icon = TYPE_ICONS[n.type];
      return {
        id: n.id,
        name: n.name,
        where: n.parent,
        icon: <Icon aria-hidden className="size-4 shrink-0" />,
      };
    });

// The pickers, the chips and their words for a space's editors.
export function useReferences(
  people: Person[],
  nodes: CoworkNode[],
  open: (n: CoworkNode) => void,
) {
  const t = useT();
  const labels: ReferenceLabels = {
    linkPage: t("cowork.ref.linkPage"),
    mention: t("cowork.ref.mention"),
    bot: t("cowork.room.bot"),
  };
  // A page is named as the tree names it now, a person as the space
  // does; one it knows not keeps the name written.
  const chip = (r: Reference) => {
    if (r.kind === "person") {
      const who = people.find((p) => p.id === r.id);
      return <ReferenceChip kind="person" name={who?.name || r.name} />;
    }
    const n = nodes.find((one) => one.id === r.id);
    return (
      <ReferenceChip
        kind="node"
        name={n?.name ?? r.name}
        onClick={n ? () => open(n) : undefined}
      />
    );
  };
  return { people, labels, chip };
}

// What links a node: each node whose body links it, as a chip.
export function Backlinks({
  cowork,
  id,
  open,
}: {
  cowork: CoworkSpace;
  id: string;
  open: (n: CoworkNode) => void;
}) {
  const t = useT();
  const read = useCallback(() => cowork.backlinks(id), [cowork, id]);
  const back = useRead(read);
  return (
    <section
      aria-label={t("cowork.backlinks")}
      className="grid grid-cols-[10rem_1fr] gap-x-4 text-sm"
    >
      <h2 className="text-muted-foreground">{t("cowork.backlinks")}</h2>
      <div className="flex flex-wrap items-center gap-y-1">
        {back.failure ? (
          <span role="alert" className="text-xs text-danger">
            {t("cowork.readFailed", { reason: back.failure })}
          </span>
        ) : back.data?.length === 0 ? (
          <span className="text-muted-foreground">
            {t("cowork.noBacklinks")}
          </span>
        ) : (
          (back.data ?? []).map((n) => (
            <ReferenceChip
              key={n.id}
              kind="node"
              name={n.name}
              onClick={() => open(n)}
            />
          ))
        )}
      </div>
    </section>
  );
}
