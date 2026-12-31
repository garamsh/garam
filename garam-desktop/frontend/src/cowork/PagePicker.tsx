import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@garam/design/ui/dialog";
import { Input } from "@garam/design/ui/input";
import { useEffect, useState } from "react";

import type { CoworkNode, CoworkSpace } from "../core/coworkCore";
import { kindIcon } from "./CoworkPicker";
import { call } from "./coworkRefusal";
import { useT } from "../i18n";
import { message } from "../lib/message";

// Which of an organization's pages a task is to link.
export function PagePicker({
  cowork,
  choose,
}: {
  cowork: CoworkSpace;
  // The page chosen, or none where the window is closed.
  choose: (page?: CoworkNode) => void;
}) {
  const t = useT();
  const [pages, setPages] = useState<CoworkNode[]>();
  const [failed, setFailed] = useState<string>();
  const [search, setSearch] = useState("");
  useEffect(() => {
    let gone = false;
    call(cowork.tree()).then(
      (all) => !gone && setPages(all),
      (error: unknown) => !gone && setFailed(message(error, t)),
    );
    return () => {
      gone = true;
    };
  }, [cowork]);
  const needle = search.trim().toLowerCase();
  const shown = pages?.filter((one) => one.name.toLowerCase().includes(needle));
  return (
    <Dialog open onOpenChange={(open) => !open && choose()}>
      <DialogContent>
        <DialogTitle>{t("tasks.linkPage")}</DialogTitle>
        <DialogDescription className="sr-only">
          {t("tasks.linkPage.about")}
        </DialogDescription>
        <Input
          autoFocus
          aria-label={t("tasks.linkPage.search")}
          placeholder={t("tasks.linkPage.search")}
          value={search}
          onChange={(event) => setSearch(event.target.value)}
        />
        {failed && (
          <p role="alert" className="text-sm text-danger">
            {failed}
          </p>
        )}
        {shown?.length === 0 && (
          <p className="text-sm text-muted-foreground">
            {t("tasks.linkPage.none")}
          </p>
        )}
        <ul className="max-h-80 overflow-y-auto">
          {shown?.map((one) => {
            const Icon = kindIcon(one.type);
            return (
              <li key={one.id}>
                <button
                  type="button"
                  className="flex h-9 w-full items-center gap-2 rounded-row px-2 text-left text-sm outline-none hover:bg-muted/60 focus-visible:ring-3 focus-visible:ring-ring/50"
                  onClick={() => choose(one)}
                >
                  <Icon
                    aria-hidden
                    className="size-4 shrink-0 text-muted-foreground"
                  />
                  <span className="truncate">{one.name}</span>
                </button>
              </li>
            );
          })}
        </ul>
      </DialogContent>
    </Dialog>
  );
}
