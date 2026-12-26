import type { ReactNode } from "react";

import {
  InboxDetailHead,
  inboxHeadAction,
  OrgBadge,
} from "../components/inbox";
import type { Card, CardPort } from "../chat/card/port";
import { ChatCard } from "../chat/card/card";
import { Button } from "../ui/button";
import { InboxListRow, type RowProps } from "./row";

/** A waiting card in the list: the bot, and the question's first line. */
export function InboxCardRow({
  card,
  bot,
  ...row
}: Omit<RowProps, "title" | "reason"> & { card: Card; bot: string }) {
  return (
    <InboxListRow {...row} title={bot} reason={card.message.split("\n")[0]} />
  );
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
