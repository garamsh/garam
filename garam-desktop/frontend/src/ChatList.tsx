import type { Participant } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { InColumn } from "./ListColumn";
import { useT } from "./i18n";

// The bots the owner has a chat with, one row each.
export function ChatList({
  bots,
  open,
  working,
  choose,
}: {
  bots: Participant[];
  open?: string;
  // The ids of the bots with a task in hand.
  working: ReadonlySet<string>;
  choose: (bot: Participant) => void;
}) {
  const t = useT();
  return (
    <InColumn>
      <nav
        aria-label={t("chat.list")}
        className="flex w-60 shrink-0 flex-col gap-2"
      >
        <ul aria-label={t("chat.chats")} className="flex flex-col gap-0.5">
          {bots.map((bot) => (
            <li key={bot.id}>
              <button
                type="button"
                aria-current={bot.id === open || undefined}
                onClick={() => choose(bot)}
                className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-muted aria-[current]:bg-muted aria-[current]:font-semibold"
              >
                <HubAvatar id={bot.id} size={24} />
                <span className="min-w-0 flex-1 truncate">{bot.name}</span>
                {working.has(bot.id) && (
                  <span
                    role="img"
                    aria-label={t("chat.working")}
                    className="size-2 shrink-0 rounded-full bg-ok"
                  />
                )}
              </button>
            </li>
          ))}
        </ul>
      </nav>
    </InColumn>
  );
}
