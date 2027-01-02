import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Word } from "../messages.en";

// A button of one act, which says why it did not go through.
export function EmailTry({
  word,
  run,
}: {
  word: Word;
  run: () => Promise<void>;
}) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  return (
    <>
      <Button
        size="sm"
        variant="outline"
        className="self-start touch:h-11"
        disabled={busy}
        onClick={() => {
          setBusy(true);
          setFailure(undefined);
          run()
            .catch((error: unknown) =>
              setFailure(
                t("email.answerFailed", { reason: message(error, t) }),
              ),
            )
            .finally(() => setBusy(false));
        }}
      >
        {t(word)}
      </Button>
      {failure && (
        <p role="alert" className="text-xs text-destructive">
          {failure}
        </p>
      )}
    </>
  );
}
