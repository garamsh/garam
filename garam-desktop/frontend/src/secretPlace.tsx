import { Badge } from "@garam/design/ui/badge";
import { useState } from "react";

import { SecretKind, type Secret } from "./hub";
import { useT } from "./i18n";
import type { Word } from "./messages.en";
import { WorkspaceKind } from "./workspaceKind";

// Where a secret's or a login's value lives, from how well it is kept.
export type Place = "outside" | "inside" | "pc";

// The place of a secret of kind (ADR-0324): a model key and an HTTP
// secret are kept outside the bot, which holds a stand-in that this
// PC's egress gateway, or the hub sending a request for it, swaps for
// the value; a secret of another kind reaches no bot, so it has no
// place.
export const placeOf = (kind: Secret["kind"]): Place | undefined =>
  kind === SecretKind.KindOther ? undefined : "outside";

// The place of a bot's Claude login (bot ADR 0077): an mvmd microVM
// bot and a container bot sign in inside their own workspace, where
// neither the daemon nor the PC reads the token; a host-sandbox bot
// signs in on this PC as it is, where the bot's code can read the
// account folder. Unknown until the kind is known.
export const loginPlaceOf = (
  kind: WorkspaceKind | undefined,
): Place | undefined => {
  switch (kind) {
    case WorkspaceKind.KindMvmd:
    case WorkspaceKind.KindContainer:
      return "inside";
    case WorkspaceKind.KindHostSandbox:
      return "pc";
    default:
      return undefined;
  }
};

const LABELS: Record<Place, Word> = {
  outside: "place.outside",
  inside: "place.inside",
  pc: "place.pc",
};

const ABOUT: Record<Place, Word> = {
  outside: "place.outsideAbout",
  inside: "place.insideAbout",
  pc: "place.pcAbout",
};

// The short label of a place. Pressing it explains the difference.
// It shows nothing until the place is known, rather than a wrong one.
export function PlaceLabel({ place }: { place: Place | undefined }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  if (place === undefined) return null;
  return (
    <span className="flex flex-col gap-1">
      <span className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="cursor-pointer rounded-md"
        >
          <Badge variant={place === "pc" ? "outline" : "secondary"}>
            {t(LABELS[place])}
          </Badge>
        </button>
        {place === "pc" && (
          <span className="text-xs text-muted-foreground">
            {t("place.pcHint")}
          </span>
        )}
      </span>
      {open && (
        <span role="note" className="text-xs text-muted-foreground">
          {t(ABOUT[place])}
        </span>
      )}
    </span>
  );
}
