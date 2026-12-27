import { ChevronRightIcon, ChevronUpIcon } from "lucide-react";

import type { Participant } from "../core/hub";
import { HubAvatar } from "../components/HubAvatar";
import { useT } from "../i18n";

// The other boxes of this PC, which the owner may read.
export function OtherInboxes({
  bots,
  open,
  setOpen,
  choose,
}: {
  bots: readonly Participant[];
  open: boolean;
  setOpen: (open: boolean) => void;
  choose: (id: string) => void;
}) {
  const t = useT();
  return (
    <div className="mt-auto border-t">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="flex w-full items-center gap-2 px-4 py-3 text-left text-sm text-muted-foreground hover:bg-muted/60"
      >
        <span className="flex-1">{t("inbox.otherInboxes")}</span>
        {open ? (
          <ChevronUpIcon aria-hidden className="size-4" />
        ) : (
          <ChevronRightIcon aria-hidden className="size-4" />
        )}
      </button>
      {open && (
        <ul aria-label={t("inbox.otherInboxes")} className="flex flex-col pb-2">
          {bots.map((bot) => (
            <li key={bot.id}>
              <button
                type="button"
                onClick={() => choose(bot.id)}
                className="flex h-9 w-full items-center gap-2 px-4 text-left text-sm hover:bg-muted/60"
              >
                <HubAvatar id={bot.id} size={24} />
                <span className="min-w-0 flex-1 truncate">
                  {t("inbox.botsInbox", { name: bot.name })}
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
