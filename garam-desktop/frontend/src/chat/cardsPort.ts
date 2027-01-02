import { type Card, type CardPort, chosen } from "@garam/design/chat/card/port";
import { useEffect, useMemo, useState, useContext } from "react";
import { LinkOpener } from "../lib/linkOpener";

import {
  type Entry,
  type HubCard,
  type HubCore,
  type OrgCard,
  OWNER,
} from "../core/hub";
import { useFormat, useT } from "../i18n";
import { codeOf, message } from "../lib/message";
import { CLUSTER_BOT } from "../core/orgChats";
import { TASK_CHANGED } from "../core/tasks";

// The cards a bot asks the owner with (ADR-0432), in the shape the
// shared card draws them in.
export interface AppCard extends Card {
  bot: string;
  // The message of the turn that asked.
  task: string;
  // The organization of a cluster bot's card, empty for one of this PC.
  org: string;
  orgName: string;
  botName: string;
  refKind: string;
  unread: boolean;
  askedAt: string;
}

// How long a call waits (ADR-0483 decision 11).
const ASK_WAITS_MS = 7 * 24 * 60 * 60 * 1000;

// Asks the app to show a bot's page, where its connectors are set.
export const SHOW_BOT = "garam:show-bot";

export function drawnCard(card: HubCard | OrgCard): AppCard {
  const named = "orgName" in card ? card : undefined;
  return {
    id: card.ID,
    kind: card.Kind,
    message: card.Message,
    context: card.Context || undefined,
    multiple: card.Multiple || undefined,
    choices: (card.Choices ?? []).map((choice) => ({
      const: choice.Const,
      title: choice.Title,
      note: choice.Note || undefined,
      recommended: choice.Recommended || undefined,
    })),
    facts: (card.Facts ?? []).map((fact) => ({
      name: fact.Name,
      value: fact.Value,
      of: fact.Of || undefined,
    })),
    revision: card.Revision,
    state: card.State,
    gone: card.gone,
    contentFrom: card.contentFrom ?? undefined,
    // A call nobody answered is withdrawn 7 days after it was asked.
    expired:
      card.State === "withdrawn" &&
      "endedAt" in card &&
      !!card.endedAt &&
      Date.parse(card.endedAt) - Date.parse(card.AskedAt) >= ASK_WAITS_MS,
    answer: card.Answer
      ? {
          action: card.Answer.Action,
          pick: card.Answer.Pick || undefined,
          picks: card.Answer.Picks?.length ? card.Answer.Picks : undefined,
          words: card.Answer.Words || undefined,
          at: card.Answer.At,
        }
      : undefined,
    bot: card.Bot,
    task: card.Task,
    org: CLUSTER_BOT.test(card.Bot) ? card.Bot.slice(4).split("/")[0] : "",
    orgName: named?.orgName ?? "",
    botName: named?.botName ?? "",
    refKind: card.RefKind,
    unread: card.unread,
    askedAt: card.AskedAt,
  };
}

// The cards of a chat by the message each is drawn under: the last
// answer of the turn that asked, or else the message of that turn. A
// turn still at work shows none yet.
export function placeCards(
  cards: readonly AppCard[],
  entries: readonly Entry[],
  bot: string,
): Map<string, AppCard[]> {
  const placed = new Map<string, AppCard[]>();
  const sorted = [...cards].sort((a, b) => a.askedAt.localeCompare(b.askedAt));
  for (const card of sorted) {
    const asking = entries.find((entry) => entry.id === card.task);
    if (asking?.task === "pending" || asking?.task === "given") continue;
    const answer = entries.findLast(
      (entry) => entry.sender === bot && entry.repliedTo === card.task,
    );
    const at = (answer ?? asking)?.id;
    if (at) placed.set(at, [...(placed.get(at) ?? []), card]);
  }
  return placed;
}

// What the app does for a card. answered is called once a press was
// taken or refused, to read again what it may have changed.
export function useCardPort(
  core: Pick<
    HubCore,
    "answerCard" | "answerOrgCard" | "skillCardText" | "participants"
  >,
  answered: () => void,
): CardPort {
  const t = useT();
  const format = useFormat();
  const [me, setMe] = useState<string>();
  useEffect(() => {
    // Without a name the line says the time alone.
    core.participants().then(
      (all) => setMe(all.find((one) => one.id === OWNER)?.name),
      () => {},
    );
  }, [core]);
  const openLink = useContext(LinkOpener);
  return useMemo<CardPort>(
    () => ({
      say: (word, values) => t(word, values),
      me,
      openLink,
      settings: (card) =>
        dispatchEvent(
          new CustomEvent(SHOW_BOT, { detail: (card as AppCard).bot }),
        ),
      time: (at) => format.time(at, { hour: "numeric", minute: "2-digit" }),
      answer: async (card, revision, answer) => {
        const { bot } = card as AppCard;
        const action = answer.action;
        const pick = answer.pick ?? "";
        const words = answer.words ?? "";
        const picks = [...(answer.picks ?? [])];
        try {
          if (CLUSTER_BOT.test(bot)) {
            await core.answerOrgCard(
              bot,
              card.id,
              revision,
              action,
              pick,
              picks,
              words,
            );
          } else {
            // The owner's line in the chat is worded here, in their
            // language.
            const said = chosen(
              { ...card, answer: { ...answer, at: "" } },
              (word, values) => t(word, values),
            );
            await core.answerCard(
              card.id,
              revision,
              action,
              pick,
              picks,
              words,
              said,
            );
          }
        } finally {
          dispatchEvent(new Event(TASK_CHANGED));
          answered();
        }
      },
      changed: (error) => codeOf(error)?.code === "card.changed",
      why: (error) => message(error, t),
      // Only a card of this PC's offers a skill.
      read: (card, pick) => core.skillCardText(card.id, pick),
    }),
    [core, answered, t, format, me, openLink],
  );
}
