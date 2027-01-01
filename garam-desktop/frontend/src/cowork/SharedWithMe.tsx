import type { Page } from "@garam/design/cowork/port/model";
import { MenuEntry } from "@garam/design/menu/entry";
import { MenuProvider } from "@garam/design/menu/env";
import { FileTextIcon } from "lucide-react";
import { useEffect, useMemo } from "react";

import type { CoworkCore } from "../core/coworkCore";
import { useT } from "../i18n";
import { useRead } from "../lib/useRead";

export interface SharedRow {
  share: string;
  // The page's ID, for an organization's page.
  node?: string;
  name: string;
}

const none = async () => [];

// The pages shared with the person that a space lists apart, and the
// tree without them: an organization's space lists its own pages, the
// person's space the copies of personal pages. A page of the tree with
// pages under it stays there, which would otherwise be lost with it.
export function useSharedWithMe(
  core: CoworkCore,
  space: string,
  pages: Record<string, Page>,
) {
  const list = core.sharedWithMe?.list ?? none;
  const { data, failure, refresh } = useRead(list);
  useEffect(() => {
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  }, [refresh]);
  const mine = (data ?? []).filter((one) =>
    space === ""
      ? one.kind === "copy"
      : one.kind === "node" && one.org === space && !!one.node,
  );
  const parents = new Set(Object.values(pages).map((p) => p.parent));
  const rows: SharedRow[] = mine
    .filter((one) => !(one.node && parents.has(one.node)))
    .map((one) => ({
      share: one.share,
      node: one.node,
      name: (one.node && pages[one.node]?.title) || one.name,
    }));
  const apart = new Set(rows.map((row) => row.node));
  const tree = Object.fromEntries(
    Object.entries(pages).filter(([id]) => !apart.has(id)),
  );
  return { rows, failure, tree, refresh };
}

export function SharedGroup({
  rows,
  failure,
  current,
  open,
}: {
  rows: SharedRow[];
  // Why the list could not be read.
  failure?: string;
  current: string | null;
  open: (row: SharedRow) => void;
}) {
  const t = useT();
  const env = useMemo(() => ({ t }), [t]);
  if (rows.length === 0 && !failure) return null;
  return (
    <MenuProvider env={env}>
      <section aria-label={t("cowork.sharedWithMe")}>
        <p
          aria-hidden
          className="mt-3 flex min-h-8 items-center px-3 text-xs font-[550] text-muted-foreground select-none"
        >
          {t("cowork.sharedWithMe")}
        </p>
        {failure && (
          <p role="alert" className="px-3 py-1 text-xs text-danger">
            {t("cowork.sharedUnread", { reason: failure })}
          </p>
        )}
        <ul className="flex flex-col">
          {rows.map((row) => (
            <MenuEntry
              key={row.share}
              icon={FileTextIcon}
              label={row.name || t("cowork.untitled")}
              current={current === (row.node ?? row.share)}
              onSelect={() => open(row)}
              page
            />
          ))}
        </ul>
      </section>
    </MenuProvider>
  );
}
