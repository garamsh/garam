import { MessageToasts as BotMessageToasts } from "@garam/design/chat/message-toasts";
import { useCallback } from "react";

import { HubAvatar } from "../components/HubAvatar";
import { useShownChat } from "./shownChat";
import type { Core } from "../core/place";
import type { UnreadChats } from "../inbox/waiting";

// Tells what a bot wrote in a chat that is not on the screen, out of the
// read that counts the unread beside Chat.
export function MessageToasts({
  read,
  core,
  open,
}: {
  // Absent until the chats are read, and while they cannot be.
  read: UnreadChats | undefined;
  core: Pick<Core, "notifications">;
  open: (bot: string) => void;
}) {
  const wanted = useCallback(
    () => core.notifications().then((kinds) => kinds.chats),
    [core],
  );
  return (
    <BotMessageToasts
      read={read}
      wanted={wanted}
      shown={useShownChat()}
      face={(one) => <HubAvatar id={one.bot} size={32} />}
      open={(one) => open(one.bot)}
    />
  );
}
