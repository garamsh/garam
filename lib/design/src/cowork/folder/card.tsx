import { useState } from "react";

import type { CollectionActions } from "../collection/actions";
import { RowMenu } from "../collection/row-menu";
import { Title } from "../collection/shared";
import { useEnv } from "../env/env";
import type { Page } from "../port/model";
import { saidKind } from "./kinds";
import { Preview } from "./preview";

export function Card({
  item,
  editing,
  done,
  actions,
  readOnly,
  holds,
}: {
  item: Page;
  // Just made: its title is written on the card.
  editing: boolean;
  done: () => void;
  actions: CollectionActions;
  readOnly: boolean;
  // How many pages of a folder the person may read.
  holds?: number;
}) {
  const { t } = useEnv();
  const [pages, setPages] = useState<number>();
  const kind = saidKind(item);
  const name = item.title || t("untitled");
  return (
    <li className="group/row relative flex min-w-0 flex-col rounded-xl border border-border bg-card hover:border-ring/60">
      <Preview item={item} peek={actions.peek} counted={setPages} />
      <div className="flex min-w-0 items-center gap-1 p-3">
        <div className="min-w-0 flex-1">
          {editing ? (
            <Title
              item={item}
              editing
              done={done}
              actions={actions}
              className="relative z-10 text-sm font-medium"
            />
          ) : (
            <button
              type="button"
              onClick={() => actions.go(item.id)}
              // The whole card opens it.
              className="block w-full truncate text-left text-sm font-medium after:absolute after:inset-0 after:rounded-xl touch:min-h-11"
            >
              {name}
            </button>
          )}
          <div className="truncate text-xs text-muted-foreground">
            {kind === "pdf"
              ? pages
                ? t("folder.pdfPages", { n: pages })
                : "PDF"
              : kind === "folder" && holds
                ? t("folder.holds", { n: holds })
                : t(`folder.kind.${kind}`)}
          </div>
        </div>
        <div className="relative z-10 flex items-center">
          <RowMenu item={item} actions={actions} readOnly={readOnly} />
        </div>
      </div>
    </li>
  );
}
