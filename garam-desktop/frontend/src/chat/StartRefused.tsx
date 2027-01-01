import { Button } from "@garam/design/ui/button";
import { type ReactNode, useEffect, useState } from "react";

import { useT } from "../i18n";
import { HELP, HelpLink } from "../lib/help";
import { message } from "../lib/message";

// How long a bot's session is refused before the chat says the bot did
// not start: a start that is slow passes through the same state.
export const REFUSED_MS = 30_000;

// What the chat says of a bot that keeps being refused its session, and
// nothing until it has been for REFUSED_MS, as again after a retry.
export function useStartRefused(
  refused: boolean,
  name: string,
  retry: () => Promise<void>,
): ReactNode {
  const t = useT();
  const [tried, setTried] = useState(0);
  const [lasted, setLasted] = useState(false);
  const [failure, setFailure] = useState<string>();
  useEffect(() => {
    setLasted(false);
    if (!refused) return;
    const timer = setTimeout(() => setLasted(true), REFUSED_MS);
    return () => clearTimeout(timer);
  }, [refused, tried]);
  if (!refused || !lasted) return undefined;
  return (
    <div className="flex flex-col items-start gap-2 rounded-lg border bg-muted/50 py-2 px-3">
      <p role="alert" className="text-sm text-danger">
        {t("chat.startRefused", { name })}
      </p>
      {failure && <p className="text-xs text-danger">{failure}</p>}
      <div className="flex items-center gap-3">
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => {
            setFailure(undefined);
            retry().then(
              () => setTried((n) => n + 1),
              (error) => setFailure(message(error, t)),
            );
          }}
        >
          {t("shell.tryAgain")}
        </Button>
        <HelpLink place={HELP.botStuck} />
      </div>
    </div>
  );
}
