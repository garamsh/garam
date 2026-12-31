import { Blocks } from "@garam/design/cowork/blocks/blocks";
import { fromMarkdown } from "@garam/design/cowork/editor/markdown";
import { edited } from "@garam/design/cowork/home/edited";
import type { Page } from "@garam/design/cowork/port/model";
import { MenuEntry } from "@garam/design/menu/entry";
import { MenuProvider } from "@garam/design/menu/env";
import { Button } from "@garam/design/ui/button";
import { FileTextIcon } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";

import { RowsLoading } from "../components/Loading";
import type { CoworkCore } from "../core/coworkCore";
import type { SharedWithMeCalls } from "../core/sharedWithMe";
import { useLanguage, useT } from "../i18n";
import { useRead } from "../lib/useRead";
import { ExportDialog } from "./CoworkShare";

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

// The copy of a personal page another person shared, read and exported.
export function SharedPageScreen({
  calls,
  share,
  go,
  gone,
}: {
  calls: SharedWithMeCalls;
  share: string;
  go: (id: string) => void;
  gone: () => void;
}) {
  const t = useT();
  const { spoken } = useLanguage();
  const read = useCallback(() => calls.page(share), [calls, share]);
  const page = useRead(read);
  const [exporting, setExporting] = useState(false);
  const exporter = useMemo(() => ({ exportPage: calls.exportPage }), [calls]);
  const lines = useMemo<Page | undefined>(
    () =>
      page.data && {
        id: share,
        version: 0,
        parent: null,
        title: page.data.name,
        blocks: fromMarkdown(page.data.body ?? "", page.data.ownerName),
        values: {},
        valueBy: {},
        sheet: [],
        view: "list",
        collection: false,
        order: 0,
        by: page.data.ownerName,
        at: Date.parse(page.data.changedAt),
      },
    [page.data, share],
  );
  if (!page.data || !lines) {
    if (!page.failure) return <RowsLoading />;
    return (
      <div className="flex flex-col items-start gap-3 p-6">
        <p role="alert" className="text-xs text-danger">
          {t("cowork.readFailed", { reason: page.failure })}
        </p>
        <Button onClick={page.refresh}>{t("shell.tryAgain")}</Button>
        <Button variant="ghost" onClick={gone}>
          {t("cowork.home")}
        </Button>
      </div>
    );
  }
  const name = page.data.name || t("cowork.untitled");
  return (
    <article className="mx-auto w-full max-w-3xl px-9 py-8">
      <div className="flex items-start justify-between gap-3">
        <h1 className="text-3xl font-bold break-words">{name}</h1>
        <Button variant="outline" onClick={() => setExporting(true)}>
          {t("cowork.export")}
        </Button>
      </div>
      <p className="mt-1 mb-6 text-xs text-muted-foreground">
        {page.data.ownerName}{" "}
        {edited(page.data.changedAt, new Date(), spoken, t("cowork.justNow"))}
      </p>
      <Blocks
        page={lines}
        readOnly
        titleOf={() => undefined}
        actions={{
          go,
          setBlocks: () => {},
          setView: () => {},
          createPage: () => "",
          pickPage: () => {},
          focusTitle: () => {},
        }}
        botActions={{
          bots: [],
          ask: () => {},
          takeBack: () => {},
          taskStart: () => undefined,
        }}
      />
      {exporting && (
        <ExportDialog
          cowork={exporter}
          node={{ id: share, name }}
          close={() => setExporting(false)}
        />
      )}
    </article>
  );
}
