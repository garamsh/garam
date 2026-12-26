import type { ReactNode } from "react";

import {
  InboxDetailHead,
  inboxHeadAction,
  OrgBadge,
} from "../components/inbox";
import { type Card, type CardPort, factOf } from "../chat/card/port";
import { ChatCard } from "../chat/card/card";
import { Button } from "../ui/button";
import { InboxListRow, type RowProps } from "./row";

/**
 * A waiting card in the list: the bot, and the first line of what it
 * asks. A held send asks nothing in words, so its line is the title of
 * what would be made, or else the start of what would be sent.
 */
export function InboxCardRow({
  card,
  bot,
  ...row
}: Omit<RowProps, "title" | "reason"> & { card: Card; bot: string }) {
  const line = card.message || factOf(card, "title") || factOf(card, "text");
  return <InboxListRow {...row} title={bot} reason={line?.split("\n")[0]} />;
}

/** A waiting card beside the list, the same as its chat draws it. */
export function InboxCardPane({
  card,
  bot,
  avatar,
  organization,
  port,
  openChat,
}: {
  card: Card;
  bot: string;
  avatar: ReactNode;
  organization?: string;
  port: CardPort;
  openChat: () => void;
}) {
  return (
    <article className="flex min-h-0 min-w-0 flex-1 flex-col">
      <InboxDetailHead
        avatar={avatar}
        name={bot}
        affiliation={organization && <OrgBadge name={organization} />}
      >
        <Button
          type="button"
          variant="outline"
          size="sm"
          className={inboxHeadAction}
          onClick={openChat}
        >
          {port.say("card.openChat")}
        </Button>
      </InboxDetailHead>
      <div className="min-h-0 flex-1 overflow-y-auto px-8 py-9 max-md:px-4">
        <ChatCard key={card.id} card={card} asker={bot} port={port} />
      </div>
    </article>
  );
}
