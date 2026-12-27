import { useHeld } from "@garam/design/hooks/use-held";

import { OWNER } from "../core/hub";

// What is being written is held by what it goes to, so that leaving a
// screen keeps it. These name each of them.
export const chatDraft = (bot?: string) => ({
  org: "",
  screen: "chat",
  id: bot,
});
export const replyDraft = (box: string, other: string) => ({
  org: "",
  screen: "inboxReply",
  id: `${box}/${other}`,
});
export const NEW_MESSAGE = { org: "", screen: "inboxNew" };
// Whom a new message goes to.
export const NEW_RECIPIENT = { org: "", screen: "inboxNew", id: "to" };

// Drops what was being written to a bot, for where the bot is deleted:
// another made under its name finds nothing of it.
export function useDropDraftsTo(bot: string): () => void {
  const [, , chat] = useHeld(chatDraft(bot), "");
  const [, , reply] = useHeld(replyDraft(OWNER, bot), "");
  const [to, , recipient] = useHeld<string | undefined>(
    NEW_RECIPIENT,
    undefined,
  );
  const [, , message] = useHeld(NEW_MESSAGE, "");
  return () => {
    chat();
    reply();
    if (to !== bot) return;
    recipient();
    message();
  };
}
