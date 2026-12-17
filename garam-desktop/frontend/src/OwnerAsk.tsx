import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { AskChoice, type HubCore, type OwnerAsk as Ask } from "./hub";
import { useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";

// The word on the button of each choice.
const WORDS: Partial<Record<AskChoice, Word>> = {
  [AskChoice.ChoiceRetry]: "ask.retry",
  [AskChoice.ChoiceLeave]: "held.leave",
  [AskChoice.ChoiceReply]: "ask.reply",
  [AskChoice.ChoiceRegister]: "ask.register",
};

// A choice a bot asks the owner, and a button for each choice it
// offers. done is told when it is answered; reply, when the screen can
// open a chat, is told too, with the bot, for the choice to answer in
// the chat. Without it the choice is not offered, so no answer is taken
// that opens nothing.
export function OwnerAsk({
  core,
  ask,
  name,
  done,
  reply,
}: {
  core: HubCore;
  ask: Ask;
  name: string;
  done: () => void;
  reply?: (bot: string) => void;
}) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  // Kept here, as what failed may be gone from the next read.
  const [failure, setFailure] = useState<string>();

  const answer = (choice: AskChoice) => {
    setBusy(true);
    setFailure(undefined);
    core
      .answerOwnerAsk(ask.id, choice)
      .then(() => {
        done();
        if (choice === AskChoice.ChoiceReply) reply?.(ask.bot);
      })
      .catch((error) =>
        setFailure(t("ask.failed", { reason: message(error, t) })),
      )
      .finally(() => setBusy(false));
  };

  return (
    <div className="flex flex-col items-start gap-4">
      <h1 className="text-2xl font-bold tracking-tight break-words">
        {t("ask.title", { name })}
      </h1>
      {ask.offer ? (
        // An application waits for the owner to read the SOUL the
        // organization would read; nothing is sent before they send it
        // (ADR-0335).
        <>
          <p className="text-[15px] leading-relaxed break-words">
            {t("ask.apply", {
              bot: ask.offer.bot,
              organization: ask.offer.organization,
              name: ask.offer.name,
            })}
          </p>
          <section
            aria-label={t("ask.soul")}
            className="flex w-full flex-col gap-1"
          >
            <h2 className="text-xs font-semibold text-muted-foreground">
              {t("ask.soul")}
            </h2>
            <p className="max-h-80 overflow-y-auto rounded-md border p-3 text-sm break-words whitespace-pre-wrap">
              {ask.offer.soul}
            </p>
          </section>
        </>
      ) : (
        <p className="text-[15px] leading-relaxed break-words whitespace-pre-wrap">
          {ask.question}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        {(ask.choices ?? [])
          .filter((choice) => reply || choice !== AskChoice.ChoiceReply)
          .map((choice, i) => {
            const word = WORDS[choice];
            return (
              word && (
                <Button
                  key={choice}
                  variant={i === 0 ? "default" : "outline"}
                  disabled={busy}
                  onClick={() => answer(choice)}
                >
                  {t(word)}
                </Button>
              )
            );
          })}
      </div>
    </div>
  );
}
