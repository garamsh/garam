import { Banner } from "@garam/design/components/banner";
import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { useT } from "../i18n";
import { objectParticle } from "../lib/josa";
import { giveParts, useFailedParts } from "./madeParts";

// The line over a bot's screen where it was made without all it was to
// be given.
export function PartsNotice({ bot }: { bot: string }) {
  const t = useT();
  const failed = useFailedParts(bot);
  const [busy, setBusy] = useState(false);
  if (!failed.length) return null;
  const names = failed.map((part) => part.name).join(", ");
  return (
    <div className="px-4 pb-3">
      <Banner
        tone="warn"
        title={t("newBot.partFailed", {
          names,
          particle: objectParticle(names),
        })}
        className="items-center"
        action={
          <Button
            variant="outline"
            disabled={busy}
            onClick={() => {
              setBusy(true);
              void giveParts(bot, failed).finally(() => setBusy(false));
            }}
          >
            {t("shell.tryAgain")}
          </Button>
        }
      />
    </div>
  );
}
