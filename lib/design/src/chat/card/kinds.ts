import type { ComponentType } from "react";

import { type Card, type CardPort, factOf, type PartProps } from "./port";
import { CallEnded, callNews, CallPart } from "./call";
import { ChoosePart } from "./choose";
import { ConnectorPart } from "./connector";
import { ContactPart } from "./contact";
import { SendPart } from "./send";
import { SkillPart } from "./skill";

export interface Kind {
  part: ComponentType<PartProps>;
  // Whether the person may answer in words of their own.
  words: boolean;
  // Set where the person may only press its buttons: nothing closes it.
  bare?: boolean;
  // Whether this app can draw this card of the kind. One it cannot shows
  // what a kind that is not here shows.
  draws?: (card: Card) => boolean;
  // Drawn once it waits no longer, in place of the one line.
  closed?: ComponentType<{ card: Card; port: CardPort }>;
  // What a screen reader hears of a card once it was pressed, for a
  // kind whose presses change what the card says.
  news?: (card: Card, port: CardPort) => string;
}

// How each kind of card is drawn. A kind that is not here shows what the
// bot said and that a newer one is needed, with no button.
export const KINDS: ReadonlyMap<string, Kind> = new Map<string, Kind>([
  ["choose", { part: ChoosePart, words: true }],
  ["contact", { part: ContactPart, words: true }],
  ["skill", { part: SkillPart, words: true }],
  ["connector", { part: ConnectorPart, words: true }],
  ["send", { part: SendPart, words: false }],
  // A call an organization keeps is not told in facts yet.
  [
    "call",
    {
      part: CallPart,
      words: false,
      bare: true,
      closed: CallEnded,
      // An ended one says how it ended though its arguments are gone.
      draws: (card) =>
        card.state !== "open" || factOf(card, "tool") !== undefined,
      news: callNews,
    },
  ],
]);
