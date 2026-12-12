import { Badge } from "@garam/design/ui/badge";
import { Button } from "@garam/design/ui/button";
import { ChevronDownIcon, ChevronRightIcon, StarIcon } from "lucide-react";

import { HubAvatar } from "./HubAvatar";
import { useT } from "./i18n";
import type { Word } from "./messages.en";
import { type Star, useStars } from "./stars";

const KINDS: Record<Star["kind"], Word> = {
  chat: "starred.chat",
  document: "starred.document",
  bot: "starred.bot",
};

// The sidebar's collapsible group of starred things.
export function Starred({
  open,
  toggle,
  go,
}: {
  open: boolean;
  toggle: () => void;
  go: (star: Star) => void;
}) {
  const t = useT();
  const stars = useStars();
  const Chevron = open ? ChevronDownIcon : ChevronRightIcon;
  return (
    <div className="flex flex-col gap-0.5">
      <button
        type="button"
        aria-expanded={open}
        onClick={toggle}
        className="flex items-center gap-1 rounded-md px-2 py-1 text-xs font-semibold text-muted-foreground hover:text-foreground"
      >
        {t("sidebar.starred")}
        <Chevron aria-hidden className="size-3.5" />
      </button>
      {open && stars.all.length === 0 && (
        <p className="px-2 text-xs text-muted-foreground">
          {t("starred.empty")}
        </p>
      )}
      {open && stars.all.length > 0 && (
        <ul aria-label={t("sidebar.starred")} className="flex flex-col gap-0.5">
          {stars.all.map((star) => (
            <li
              key={`${star.kind}:${star.id}`}
              className="group flex h-row-compact items-center rounded-md hover:bg-sidebar-accent"
            >
              <button
                type="button"
                onClick={() => go(star)}
                className="flex h-full min-w-0 flex-1 items-center gap-2 px-2 text-left text-sm"
              >
                {star.kind !== "document" && (
                  <HubAvatar id={star.id} size={20} />
                )}
                <span className="truncate">{star.name}</span>
                <Badge variant="outline" className="ml-auto text-caption">
                  {t(KINDS[star.kind])}
                </Badge>
              </button>
              <Button
                variant="ghost"
                size="icon-xs"
                aria-label={t("starred.unstar", { name: star.name })}
                onClick={() => stars.toggle(star)}
              >
                <StarIcon aria-hidden className="fill-current text-primary" />
              </Button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
