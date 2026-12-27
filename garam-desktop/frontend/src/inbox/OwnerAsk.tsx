import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { AskChoice, type HubCore, type OwnerAsk as Ask } from "../core/hub";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Word } from "../messages.en";

// The word on the button of each choice.
const WORDS: Partial<Record<AskChoice, Word>> = {
  [AskChoice.ChoiceLeave]: "held.leave",
  [AskChoice.ChoiceRegister]: "ask.register",
};

// An application a bot asks the owner to send, and a button for each
// choice it offers. done is told when it is answered. What else a bot
// asks its owner is a task's (ADR-0377), so no choice opens the chat
// and reply is told nothing.
export function OwnerAsk({
  core,
  ask,
  name,
  done,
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
      .then(done)
      .catch((error) =>
        setFailure(t("ask.failed", { reason: message(error, t) })),
      )
      .finally(() => setBusy(false));
  };

  return (
    <div className="flex flex-col items-start gap-4">
      <h1 className="screen-title wrap-anywhere">{t("ask.title", { name })}</h1>
      {ask.offer && (
        // An application waits for the owner to read the SOUL the
        // organization would read; nothing is sent before they send it
        // (ADR-0335).
        <>
          <p className="text-[15px] leading-relaxed wrap-anywhere">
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
            <p className="max-h-80 overflow-y-auto rounded-md border p-3 text-sm wrap-anywhere whitespace-pre-wrap">
              {ask.offer.soul}
            </p>
          </section>
        </>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        {(ask.choices ?? []).map((choice, i) => {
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
