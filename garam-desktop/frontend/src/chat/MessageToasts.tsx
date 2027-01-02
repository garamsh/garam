import { MessageToasts as BotMessageToasts } from "@garam/design/chat/message-toasts";
import { useCallback, useMemo } from "react";

import { HubAvatar } from "../components/HubAvatar";
import { useT } from "../i18n";
import { failedWord } from "./failed";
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
  open: (bot: string, chat?: string) => void;
}) {
  const wanted = useCallback(
    () => core.notifications().then((kinds) => kinds.chats),
    [core],
  );
  const t = useT();
  const said = useMemo(
    () =>
      read && {
        ...read,
        chats: read.chats.map((one) => {
          const failure = failedWord(one.failed);
          return failure ? { ...one, body: t(failure) } : one;
        }),
      },
    [read, t],
  );
  return (
    <BotMessageToasts
      read={said}
      wanted={wanted}
      shown={useShownChat()}
      face={(one) => <HubAvatar id={one.bot} size={32} />}
      open={(one) => open(one.bot, one.chat)}
    />
  );
}
