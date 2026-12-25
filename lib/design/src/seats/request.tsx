import { type ReactNode, useState } from "react";

import { InboxLetter } from "../inbox/reading";
import { Button } from "../ui/button";
import { INK } from "./dialog";
import { useEnv } from "./env";
import type { SeatTerms } from "./model";
import { Terms, TermsChange } from "./terms";

// An organization's request for a member's bot, or the later terms of
// the seat it is in, read in the Inbox. Only an app that runs bots can
// accept: without `accept` the screen says where to.
export function SeatRequest({
  organization,
  when,
  terms,
  before,
  accept,
  decline,
}: {
  organization: string;
  // Who asks and when, as the app says it.
  when: ReactNode;
  terms: SeatTerms;
  // The terms the bot runs with, for a change of them.
  before?: SeatTerms;
  // Opens what accepting asks for, or accepts a change at once. It gets
  // the button pressed.
  accept?: (on: HTMLElement) => void;
  decline?: () => Promise<unknown>;
}) {
  const { t, why } = useEnv();
  const subject = t(before ? "seat.request.changed" : "seat.request.subject", {
    organization,
    name: terms.name,
  });
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  return (
    <InboxLetter subject={subject} when={when}>
      <div className="flex flex-col gap-4">
        {before ? (
          <TermsChange before={before} after={terms} />
        ) : (
          <Terms terms={terms} />
        )}
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {t("seat.failed", { reason: failure })}
          </p>
        )}
        {accept && decline ? (
          <div className="flex gap-2">
            <Button
              size="lg"
              className={INK}
              disabled={busy}
              onClick={(event) => accept(event.currentTarget)}
            >
              {t("seat.accept.action")}
            </Button>
            <Button
              variant="outline"
              size="lg"
              disabled={busy}
              onClick={() => {
                setBusy(true);
                setFailure(undefined);
                decline().then(
                  () => setBusy(false),
                  (error: unknown) => {
                    setFailure(why(error));
                    setBusy(false);
                  },
                );
              }}
            >
              {t("seat.decline")}
            </Button>
          </div>
        ) : (
          <div className="flex flex-col gap-1.5 text-sm text-muted-foreground">
            <p>{t("seat.accept.codex")}</p>
            <p>{t("seat.request.onDesktop")}</p>
          </div>
        )}
      </div>
    </InboxLetter>
  );
}
