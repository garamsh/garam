import { BotLookPicker } from "@garam/design/components/bot-look-picker";
import { parseBotLook } from "@garam/design/lib/bot-look";
import { Button } from "@garam/design/ui/button";
import { useContext, useState } from "react";

import type { HubCore } from "./hub";
import { LooksContext } from "./HubAvatar";
import { useT } from "./i18n";
import { message } from "./message";

// Changes how a bot of the hub looks. A bot put on this PC from garam
// is not the hub's, and has no look to keep.
export function BotLookSetting({
  core,
  id,
  saved,
}: {
  core: HubCore;
  id: string;
  // The look was kept: the bots are read again.
  saved: () => void;
}) {
  const kept = useContext(LooksContext).get(id);
  // The look being tried on, absent while the picker is closed.
  const [draft, setDraft] = useState<ReturnType<typeof parseBotLook>>();
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  if (kept === undefined) return null;
  if (!draft) {
    return (
      <Button
        variant="outline"
        size="sm"
        className="self-start"
        onClick={() => setDraft(parseBotLook(kept, id))}
      >
        {t("botLook.change")}
      </Button>
    );
  }
  const save = () => {
    setBusy(true);
    setFailure(undefined);
    core.setLook(id, JSON.stringify(draft)).then(
      () => {
        setBusy(false);
        setDraft(undefined);
        saved();
      },
      (error: unknown) => {
        setBusy(false);
        setFailure(t("botLook.saveFailed", { reason: message(error, t) }));
      },
    );
  };
  return (
    <section
      aria-label={t("botLook.title")}
      className="flex flex-col gap-3 rounded-xl border bg-card px-4 py-3"
    >
      <BotLookPicker value={draft} onChange={setDraft} />
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button
          variant="outline"
          onClick={() => setDraft(undefined)}
          disabled={busy}
        >
          {t("botLook.cancel")}
        </Button>
        <Button onClick={save} disabled={busy}>
          {busy ? t("botLook.saving") : t("botLook.save")}
        </Button>
      </div>
    </section>
  );
}
