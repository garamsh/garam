import { useHeld } from "@garam/design/hooks/use-held";

import { NEW_MESSAGE, NEW_RECIPIENT } from "../chat/drafts";
import type { Participant } from "../core/hub";
import { HubAvatar } from "../components/HubAvatar";
import { useT } from "../i18n";
import { Compose, type Counterpart } from "./InboxThread";

// A new message: whom it goes to, chosen among this PC's bots, and what
// it says. It lands in their Inbox and wakes nobody.
export function NewMessage({
  bots,
  counterpart,
  send,
}: {
  bots: readonly Participant[];
  counterpart: (id: string) => Counterpart;
  send: (to: string, body: string) => Promise<void>;
}) {
  const t = useT();
  const [to, setTo] = useHeld<string | undefined>(NEW_RECIPIENT, undefined);
  const chosen = to === undefined ? undefined : counterpart(to);
  return (
    <div className="flex max-w-2xl flex-col gap-4 overflow-y-auto px-7 py-7">
      <h1 className="screen-title">{t("inbox.newMessage")}</h1>
      <fieldset className="flex flex-col gap-1">
        <legend className="mb-1 text-sm font-semibold">{t("inbox.to")}</legend>
        {bots.length === 0 && (
          <p className="text-sm text-muted-foreground">{t("inbox.noOneTo")}</p>
        )}
        {bots.map((bot) => {
          const one = counterpart(bot.id);
          return (
            <button
              key={bot.id}
              type="button"
              aria-pressed={to === bot.id}
              onClick={() => setTo(bot.id)}
              className="flex items-center gap-2.5 rounded-lg p-2 text-left hover:bg-muted/60 aria-pressed:bg-primary/10"
            >
              <HubAvatar id={bot.id} size={28} />
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="truncate text-sm font-semibold">
                  {one.name}
                </span>
                <span className="truncate text-xs text-muted-foreground">
                  {one.who}
                </span>
              </span>
            </button>
          );
        })}
      </fieldset>
      <Compose
        about={NEW_MESSAGE}
        label={
          chosen
            ? t("inbox.messageTo", { name: chosen.name })
            : t("inbox.pickSomeone")
        }
        disabled={!chosen}
        // Once sent, whom it went to is chosen no longer, so the next
        // message does not go there unasked.
        send={(body) =>
          to
            ? send(to, body).then(() =>
                setTo((now) => (now === to ? undefined : now)),
              )
            : Promise.resolve()
        }
      />
      <p className="text-xs text-muted-foreground">
        {t("inbox.landsEvenOff")}{" "}
        {chosen?.bot && t("inbox.botReadsLater", { name: chosen.name })}
      </p>
    </div>
  );
}
