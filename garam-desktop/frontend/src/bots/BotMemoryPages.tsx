import { useCallback, useState } from "react";

import {
  type CoworkNode,
  type CoworkSpace,
  MEMORY,
  NodeType,
} from "../core/coworkCore";
import { useT } from "../i18n";
import { Markdown } from "../components/Markdown";
import { message } from "../lib/message";
import { useRead } from "../lib/useRead";

// The pages of a bot's memory, `.memory/<bot>`, which no tree, search
// or palette lists: each opens here to be read. Nothing is written to
// the memory from the app, so they open as text and not in the editor.
export function BotMemoryPages({
  cowork,
  bot,
}: {
  cowork: CoworkSpace;
  bot: string;
}) {
  const t = useT();
  const read = useCallback(async () => {
    // A bot that has not reached its memory has no drawer to read.
    const drawer = (await cowork.children(MEMORY)).find((n) => n.name === bot);
    return drawer ? cowork.children(drawer.path) : [];
  }, [cowork, bot]);
  const pages = useRead(read);
  return (
    <div className="flex flex-col gap-2">
      <h3 className="text-sm font-medium">{t("settings.memoryPages")}</h3>
      {pages.failure ? (
        <p role="alert" className="text-xs text-danger">
          {t("settings.memoryFailed", { reason: pages.failure })}
        </p>
      ) : pages.data?.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          {t("settings.memoryPagesNone")}
        </p>
      ) : pages.data ? (
        <Pages
          cowork={cowork}
          label={t("settings.memoryPages")}
          pages={pages.data}
        />
      ) : null}
    </div>
  );
}

function Pages({
  cowork,
  label,
  pages,
}: {
  cowork: CoworkSpace;
  label: string;
  pages: CoworkNode[];
}) {
  return (
    <ul aria-label={label} className="flex flex-col divide-y rounded-xl border">
      {pages.map((page) => (
        <Page key={page.id} cowork={cowork} page={page} />
      ))}
    </ul>
  );
}

// One page of the memory: a press reads its body, and what it holds.
function Page({ cowork, page }: { cowork: CoworkSpace; page: CoworkNode }) {
  const t = useT();
  const [open, setOpen] = useState<{ body: string; inside: CoworkNode[] }>();
  const [failure, setFailure] = useState<string>();
  const toggle = () => {
    setFailure(undefined);
    if (open) return setOpen(undefined);
    Promise.all([
      cowork.node(page.id),
      page.type === NodeType.NodeDrawer ? cowork.children(page.path) : [],
    ]).then(
      ([node, inside]) => setOpen({ body: node.body ?? "", inside }),
      (error: unknown) => setFailure(message(error, t)),
    );
  };
  return (
    <li>
      <button
        type="button"
        aria-expanded={!!open}
        onClick={toggle}
        className="flex w-full px-4 py-2 text-left text-sm hover:bg-muted/40 touch:min-h-11 touch:items-center"
      >
        {page.name}
      </button>
      {failure && (
        <p role="alert" className="px-4 pb-2 text-xs text-danger">
          {t("settings.memoryFailed", { reason: failure })}
        </p>
      )}
      {open && (
        <div className="flex flex-col gap-2 px-4 pb-3">
          {open.body && <Markdown text={open.body} page />}
          {open.inside.length > 0 && (
            <Pages cowork={cowork} label={page.name} pages={open.inside} />
          )}
        </div>
      )}
    </li>
  );
}
