import { chatColumn, chatHead } from "@garam/design/chat/shape";
import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import type * as app from "../../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type { RemoteFarCalls } from "../../core/remote";
import { useFormat, useT } from "../../i18n";
import { message } from "../../lib/message";
import { Named } from "./Named";
import { atDate, ga } from "./useFars";

// What was said from here to another PC, will not be done and has no chat
// left to show in. It stays until the owner deletes it, or its time ends.
export function FarLost({
  calls,
  words,
}: {
  calls: RemoteFarCalls;
  words: readonly app.RemoteFarLost[];
}) {
  const t = useT();
  const format = useFormat();
  const [failure, setFailure] = useState<string>();
  const act = (call: Promise<void>) => {
    setFailure(undefined);
    call.catch((error: unknown) =>
      setFailure(t("far.failed", { reason: message(error, t) })),
    );
  };
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <header className={chatHead}>
        <h1 className="truncate text-sm leading-5 font-semibold">
          {t("far.lost")}
        </h1>
      </header>
      <div className="min-h-0 flex-1 overflow-y-auto px-4">
        <ul className={chatColumn}>
          {words.map((one) => (
            <li
              key={one.ID}
              className="flex min-w-0 flex-col items-start gap-1 rounded-xl border p-3"
            >
              <p className="text-xs text-muted-foreground">
                <Named
                  word="far.undelivered"
                  name={one.Name}
                  values={{ ga: ga(one.Name) }}
                />
                {" · "}
                {format.dateTime(atDate(one.At).toISOString(), {
                  dateStyle: "medium",
                  timeStyle: "short",
                })}
              </p>
              <p
                dir="auto"
                className="max-w-full text-read leading-chat wrap-anywhere whitespace-pre-wrap"
              >
                {one.Text}
              </p>
              <div className="flex gap-1">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="-ml-2"
                  onClick={() => act(navigator.clipboard.writeText(one.Text))}
                >
                  {t("transcript.copy")}
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => act(calls.forgetLost(one.ID))}
                >
                  {t("far.forget")}
                </Button>
              </div>
            </li>
          ))}
        </ul>
        {failure && (
          <p role="alert" className="mx-auto text-xs text-danger">
            {failure}
          </p>
        )}
      </div>
    </div>
  );
}
