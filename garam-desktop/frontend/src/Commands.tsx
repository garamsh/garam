import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@garam/design/ui/dialog";
import { Input } from "@garam/design/ui/input";
import { useState } from "react";

import { useT } from "./i18n";

export interface Command {
  key: string;
  label: string;
  // The keys that run it without the list, as written for a person.
  keys?: string;
  run: () => void;
}

// The list of what a key or a click can do, with the keys of each: the
// palette Ctrl+K opens and the help for the shortcuts.
export function Commands({
  commands,
  open,
  setOpen,
}: {
  commands: Command[];
  open: boolean;
  setOpen: (open: boolean) => void;
}) {
  const t = useT();
  const [query, setQuery] = useState("");
  const found = commands.filter((one) =>
    one.label.toLowerCase().includes(query.trim().toLowerCase()),
  );
  const close = (to: boolean) => {
    setOpen(to);
    if (!to) setQuery("");
  };
  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent className="max-w-md gap-2">
        <DialogTitle>{t("commands.title")}</DialogTitle>
        <DialogDescription className="sr-only">
          {t("commands.title")}
        </DialogDescription>
        <Input
          autoFocus
          aria-label={t("commands.find")}
          placeholder={t("commands.find")}
          value={query}
          onChange={(event) => setQuery(event.target.value)}
        />
        <ul aria-label={t("commands.title")} className="flex flex-col">
          {found.map((one) => (
            <li key={one.key}>
              <button
                type="button"
                onClick={() => {
                  close(false);
                  one.run();
                }}
                className="flex h-9 w-full items-center gap-2 rounded-md px-2 text-left text-sm hover:bg-muted"
              >
                <span className="min-w-0 flex-1 truncate">{one.label}</span>
                {one.keys && (
                  <kbd className="shrink-0 rounded-sm bg-muted px-1.5 text-xs text-muted-foreground">
                    {one.keys}
                  </kbd>
                )}
              </button>
            </li>
          ))}
          {found.length === 0 && (
            <li className="px-2 py-1.5 text-sm text-muted-foreground">
              {t("commands.none")}
            </li>
          )}
        </ul>
      </DialogContent>
    </Dialog>
  );
}
