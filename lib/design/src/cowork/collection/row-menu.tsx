import { MoreHorizontalIcon } from "lucide-react";
import { useState } from "react";

import { cn } from "../../lib/class-names";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { reveal } from "../env/design";
import { useDesign, useEnv } from "../env/env";
import { MenuEntries } from "../page/menu-entries";
import { trashEntry } from "../page/more";
import type { Page } from "../port/model";
import type { CollectionActions } from "./actions";

// What is done with one page of a list: moved, downloaded where it is a
// file, and put in the trash (ADR-0388 decision 5). A reader gets the
// download alone, and no button where that leaves nothing.
export function RowMenu({
  item,
  actions,
  readOnly,
}: {
  item: Page;
  actions: Pick<CollectionActions, "move" | "trash" | "mayWrite">;
  readOnly: boolean;
}) {
  const { t, files } = useEnv();
  const design = useDesign();
  const [unsaved, setUnsaved] = useState(false);
  const download = item.file && files ? files : undefined;
  const writable = !readOnly && (actions.mayWrite?.(item) ?? true);
  const move = writable ? actions.move : undefined;
  const trash = writable ? actions.trash : undefined;
  if (!download && !move && !trash) return null;
  const name = item.title || t("untitled");
  return (
    <>
      {unsaved && (
        <span role="alert" className="shrink-0 text-xs text-destructive">
          {t("file.notDownloaded")}
        </span>
      )}
      <DropdownMenu>
        <DropdownMenuTrigger
          aria-label={t("row.more", { name })}
          className={cn(
            "flex size-6 shrink-0 items-center justify-center rounded text-muted-foreground hover:bg-muted touch:size-11",
            reveal(design, "row"),
          )}
        >
          <MoreHorizontalIcon className="size-3.5" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-auto min-w-44">
          <MenuEntries
            entries={[
              ...(move
                ? [
                    {
                      id: "move",
                      label: t("row.move"),
                      run: () => move(item.id),
                    },
                  ]
                : []),
              ...(download
                ? [
                    {
                      id: "download",
                      label: t("file.download", { name }),
                      // What was not saved is asked for again by the same
                      // item.
                      run: () => {
                        setUnsaved(false);
                        download
                          .download(item.id)
                          .catch(() => setUnsaved(true));
                      },
                    },
                  ]
                : []),
              ...(trash ? [trashEntry(t, () => trash(item.id))] : []),
            ]}
          />
        </DropdownMenuContent>
      </DropdownMenu>
    </>
  );
}
