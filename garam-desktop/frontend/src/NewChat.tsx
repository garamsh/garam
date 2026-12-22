import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@garam/design/ui/dialog";
import { Input } from "@garam/design/ui/input";
import { SearchIcon, XIcon } from "lucide-react";
import { useRef, useState } from "react";

import type { Participant } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { useT } from "./i18n";

// The dialog a chat is started from: the bots found by name or place,
// one of them chosen.
export function NewChat({
  everyone,
  where,
  close,
  choose,
}: {
  // Those a chat can be started with.
  everyone: Participant[];
  // Where each bot runs, by id, once the core has said.
  where: ReadonlyMap<string, string>;
  close: () => void;
  choose: (one: Participant) => void;
}) {
  const t = useT();
  const [query, setQuery] = useState("");
  const [picked, setPicked] = useState<string>();
  // A chat started takes the focus into its message box, which the
  // dialog would else give back to what opened it.
  const started = useRef(false);
  const found = everyone.filter((one) =>
    `${one.name} ${where.get(one.id) ?? ""}`
      .toLowerCase()
      .includes(query.trim().toLowerCase()),
  );
  // One the search hides is not chosen, so Enter starts nothing unseen.
  const chosen = found.find((one) => one.id === picked);
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent
        className="gap-0 rounded-2xl p-0 sm:max-w-120"
        // An Escape that cancels an input method's composition is the
        // input method's.
        onEscapeKeyDown={(event) => {
          if (event.isComposing || event.keyCode === 229)
            event.preventDefault();
        }}
        onCloseAutoFocus={(event) => {
          if (started.current) event.preventDefault();
        }}
      >
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (!chosen) return;
            started.current = true;
            choose(chosen);
          }}
          className="flex min-w-0 flex-col"
        >
          <DialogTitle className="pt-4 pr-12 pl-5 text-lg font-name">
            {t("chat.new")}
          </DialogTitle>
          <div className="flex min-w-0 flex-col gap-3.5 px-5 pt-3.5 pb-1">
            <label className="flex flex-col gap-1.5 text-xs font-medium">
              {t("chat.to")}
              <span className="relative">
                <SearchIcon
                  aria-hidden
                  className="pointer-events-none absolute top-1/2 left-2.5 size-3.75 -translate-y-1/2 text-muted-foreground"
                />
                <Input
                  autoFocus
                  placeholder={t("chat.nameBot")}
                  className="h-9 pl-8 font-normal"
                  value={query}
                  onChange={(event) => setQuery(event.target.value)}
                />
              </span>
            </label>
            {chosen && (
              <button
                type="button"
                onClick={() => setPicked(undefined)}
                aria-label={t("chat.unpick", { name: chosen.name })}
                className="flex h-7 max-w-full items-center gap-1.5 self-start rounded-full border px-2.5 text-xs touch:h-11"
              >
                <span className="truncate">{chosen.name}</span>
                <XIcon aria-hidden className="size-3 shrink-0" />
              </button>
            )}
            {found.length === 0 && (
              <p className="px-2 py-1.5 text-sm text-muted-foreground">
                {t("chat.noMatch")}
              </p>
            )}
            <fieldset className="max-h-72 overflow-y-auto rounded-lg border p-1">
              <legend className="sr-only">{t("chat.bots")}</legend>
              {found.map((one) => (
                <label
                  key={one.id}
                  className="flex h-10 cursor-pointer items-center gap-2.5 rounded-sm px-2 text-sm hover:bg-muted touch:h-11"
                >
                  <input
                    type="radio"
                    name="chat-with"
                    checked={one.id === picked}
                    onChange={() => setPicked(one.id)}
                    className="size-4 shrink-0 accent-primary"
                  />
                  <span aria-hidden className="shrink-0">
                    <HubAvatar id={one.id} size={26} />
                  </span>
                  <span className="min-w-0 flex-1 truncate">{one.name}</span>
                  <span className="max-w-40 shrink-0 truncate text-xs text-muted-foreground">
                    {one.role || where.get(one.id)}
                  </span>
                </label>
              ))}
            </fieldset>
          </div>
          <div className="flex justify-end gap-2 px-5 pt-3.5 pb-4.5">
            <Button type="button" variant="outline" onClick={close}>
              {t("chat.cancel")}
            </Button>
            <Button type="submit" disabled={!chosen}>
              {t("chat.start")}
            </Button>
          </div>
        </form>
        <DialogDescription className="sr-only">
          {t("chat.newAbout")}
        </DialogDescription>
      </DialogContent>
    </Dialog>
  );
}
