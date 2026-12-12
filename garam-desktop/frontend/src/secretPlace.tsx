import { Badge } from "@garam/design/ui/badge";
import { useState } from "react";

import { SecretKind, type Secret } from "./hub";
import { useT } from "./i18n";
import type { Word } from "./messages.en";

// Where a secret's or a login's value lives, from how well it is kept.
export type Place = "outside" | "inside" | "pc";

// The place of a secret of kind where the bot runs, in an mvmd microVM
// or not (ADR-0247, bot ADR-0077 decision 6): a model key and an HTTP
// secret are kept outside the bot, which holds a stand-in; any other
// secret is inside the isolated bot; without mvmd every one is on this
// PC as it is.
export const placeOf = (
  kind: Secret["kind"],
  onMvmd: boolean | undefined,
): Place | undefined => {
  if (onMvmd === undefined) return undefined;
  if (!onMvmd) return "pc";
  return kind === SecretKind.KindOther ? "inside" : "outside";
};

// The place of a bot's Claude login. It is signed in inside the bot on
// mvmd, and a PC's own folder otherwise.
export const loginPlaceOf = (onMvmd: boolean | undefined): Place | undefined =>
  onMvmd === undefined ? undefined : onMvmd ? "inside" : "pc";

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
