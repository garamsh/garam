import { z } from "zod";

import { garamFetchAuthenticated, parserFor } from "@/lib/garam";
import type { components } from "@garam/platform-sdk-ts/api";

import { orgPath, refusableRead, type RefusableRead } from "./orgs";

/** One thing a member or bot said, to another or to a group (ADR-0274). */
export type ChatMessage = components["schemas"]["ChatMessage"];
/** A chat the caller takes part in, with its last message and unread count. */
export type Conversation = components["schemas"]["Conversation"];
export type ChatList = components["schemas"]["ChatList"];

const ChatMessageParser = parserFor<ChatMessage>()(
  z.object({
    id: z.string(),
    kind: z.literal("chat"),
    sender: z.string(),
    recipient: z.string(),
    toGroup: z.boolean(),
    body: z.string(),
    repliedTo: z.string().optional(),
    sentAt: z.string(),
  }),
);

const ChatListParser = parserFor<ChatList>()(
  z.object({
    conversations: z.array(
      z.object({
        with: z.string(),
        group: z.boolean(),
        last: ChatMessageParser.optional(),
        unread: z.number(),
      }),
    ),
    unread: z.number(),
  }),
);

const ChatMessageListParser = parserFor<
  components["schemas"]["ChatMessageList"]
>()(z.object({ messages: z.array(ChatMessageParser) }));

/**
 * The caller's conversations, the latest first (`iam:chat.read`): a
 * refusal is said as one, and an unanswered read is not an empty list.
 */
export function lookupChats(org: string): Promise<RefusableRead<ChatList>> {
  return refusableRead(
    garamFetchAuthenticated(`/orgs/${orgPath(org)}/chat`, ChatListParser),
  );
}

/** The latest messages of one conversation, oldest first (`iam:chat.read`). */
export function lookupChatMessages(
  org: string,
  withGrn: string,
): Promise<RefusableRead<ChatMessage[]>> {
  return refusableRead(
    garamFetchAuthenticated(
      `/orgs/${orgPath(org)}/chat/messages?with=${encodeURIComponent(withGrn)}`,
      ChatMessageListParser,
    ).then((list) => list.messages),
  );
}
