import type { ContentSource } from "../content-from";
import type { ReactNode } from "react";

import type { CardSay } from "../words";

/**
 * A card as garam answers it (ADR-0432). `message` and the choices'
 * `title` and `note` are the bot's words; `facts` are what garam filled
 * in. The two are drawn in places of their own.
 */
export interface Card {
  id: string;
  // `choose`, `contact`, `skill`, `connector`, `send` or `call`. It is no
  // closed list, as `state` is none.
  kind: string;
  message: string;
  // What the bot says of the situation the person decides from.
  context?: string;
  // Whether an answer takes several choices.
  multiple?: boolean;
  choices: readonly CardChoice[];
  facts: readonly CardFact[];
  // The digest a press names.
  revision: string;
  state: string;
  // Withdrawn because what it asked about no longer waits, and not
  // because the bot asked again.
  gone?: boolean;
  // The services whose content the card shows.
  contentFrom?: readonly ContentSource[];
  // Withdrawn because nobody answered it in time.
  expired?: boolean;
  answer?: {
    action: string;
    pick?: string;
    // What was pressed of a card that takes several.
    picks?: readonly string[];
    words?: string;
    at: string;
  };
}

export interface CardChoice {
  const: string;
  title: string;
  note?: string;
  // The one the bot suggests.
  recommended?: boolean;
}

/**
 * One thing garam says of a choice's target: its `name`, the
 * `affiliation` it belongs to, its `source` (`public`, `github`,
 * `file`, `own` or `org`, of which `affiliation` names the
 * organization; of a connector, its address), its `summary`. Of a held
 * send it is its `title` and `text`; its `scope` (`recipient`, or
 * `organization` with that `organization`), without which it is not
 * allowed for good; its `move`, `due`, `parent`, `question` and each
 * `button`; its `thread`, or the `quote` with what is `before` and
 * `after` it; and `unshown`, where part of that could not be read.
 */
export interface CardFact {
  name: string;
  value: string;
  // The `const` of the choice it is of; absent for the card as a whole.
  of?: string;
}

export interface CardAnswer {
  action: "accept" | "decline" | "cancel";
  pick?: string;
  picks?: readonly string[];
  words?: string;
}

/** What a card asks of the app that draws it. */
export interface CardPort {
  say: CardSay;
  // A time as the person reads it.
  time: (at: string) => string;
  // The one way a press leaves a card.
  answer: (card: Card, revision: string, answer: CardAnswer) => Promise<void>;
  // Whether a refusal says that the card changed; the app then gives
  // the card as it now is.
  changed: (error: unknown) => boolean;
  // A failed answer in the app's words.
  why: (error: unknown) => string;
  // The face of a contact a choice stands for.
  face?: (card: Card, pick: string) => ReactNode;
  // The name of the person who answers, shown with how a call ended.
  me?: string;
  // Opens an address outside the app. Without it a link of the page does.
  openLink?: (url: string) => void;
  // Opens the settings where a call's bot is set to ask. Without it no
  // card offers to.
  settings?: (card: Card) => void;
  // The text of a skill a choice stands for. Without it no card offers
  // to read one.
  read?: (card: Card, pick: string) => Promise<string>;
}

// What one kind's part of a card is given.
export interface PartProps {
  card: Card;
  port: CardPort;
  // While an answer is on its way.
  busy: boolean;
  press: (answer: CardAnswer) => void;
}

export function factOf(
  card: Card,
  name: string,
  of?: string,
): string | undefined {
  return card.facts.find((fact) => fact.name === name && fact.of === of)?.value;
}

/** What the person chose, in the words the card drew it in. */
// The values a call's buttons are pressed with: the hub's own, in
// lib/card.
export const CALL_PICKS = {
  allow: "allow_once",
  deny: "reject_once",
  again: "send_again",
  end: "end",
} as const;

export function chosen(card: Card, say: CardSay): string {
  const answer = card.answer;
  if (!answer) return "";
  if (answer.action === "cancel") return say("card.closed");
  if (answer.action === "decline") return say("card.declined");
  if (answer.words) return answer.words;
  const pick = answer.pick ?? "";
  if (card.kind === "send") {
    return say(
      pick === "allow_always"
        ? "card.send.always"
        : pick === "reject_once"
          ? "card.send.not"
          : "card.send",
    );
  }
  if (card.kind === "call") {
    return say(
      pick === CALL_PICKS.deny
        ? "card.call.denied"
        : pick === CALL_PICKS.end
          ? "card.call.givenUp"
          : "card.call.allowed",
    );
  }
  if (card.kind === "connector") {
    return say(pick === "reject_once" ? "card.notGive" : "card.give");
  }
  return own(card) ? chosenLines(card, say).join(", ") : named(card, pick);
}

// The label of the target a pick is of.
function named(card: Card, pick: string): string {
  return (
    factOf(card, "name", pick) ??
    card.choices.find((choice) => choice.const === pick)?.title ??
    ""
  );
}

// Whether the answer is of the bot's own choices, which may be several.
function own(card: Card): boolean {
  return (
    card.answer?.action === "accept" &&
    !card.answer.words &&
    (card.kind === "choose" || card.kind === "contact")
  );
}

/**
 * What the person chose of the bot's own choices, one line for each; of
 * every other answer, the one line `chosen` says.
 */
export function chosenLines(card: Card, say: CardSay): string[] {
  const answer = card.answer;
  if (!answer) return [];
  if (!own(card)) return [chosen(card, say)];
  const picks = answer.picks?.length ? answer.picks : [answer.pick ?? ""];
  return picks.map((pick) => named(card, pick));
}
