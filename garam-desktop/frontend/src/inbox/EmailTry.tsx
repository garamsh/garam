import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { useT } from "../i18n";
import type { Word } from "../messages.en";
import { emailWhy } from "./emailWhy";

// A button of one act, which says why it did not go through. One of more
// than one part answers itself what is said of those that did not.
export function EmailTry({
  word,
  run,
}: {
  word: Word;
  run: () => Promise<string | void>;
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
            .then(
              (said) => setFailure(said || undefined),
              (error: unknown) => setFailure(emailWhy(error, t)),
            )
            .finally(() => setBusy(false));
        }}
      >
        {t(word)}
      </Button>
      {failure && (
        <p
          role="alert"
          className="text-xs whitespace-pre-line text-destructive"
        >
          {failure}
        </p>
      )}
    </>
  );
}
