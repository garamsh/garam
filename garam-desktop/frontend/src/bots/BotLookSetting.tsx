import {
  BotLookPicker,
  type BotLookPickerWords,
} from "@garam/design/components/bot-look-picker";
import { parseBotLook } from "@garam/design/lib/bot-look";
import { Button } from "@garam/design/ui/button";
import { useContext, useState } from "react";

import type { HubCore } from "../core/hub";
import { LooksContext } from "../components/HubAvatar";
import { useT } from "../i18n";
import { message } from "../lib/message";

// The picker's words, from this app's messages.
function useBotLookWords(): BotLookPickerWords {
  const t = useT();
  return {
    preview: t("botLook.preview"),
    character: t("botLook.character"),
    color: t("botLook.color"),
    headwear: t("botLook.headwear"),
    face: t("botLook.face"),
    tool: t("botLook.tool"),
    noHeadwear: t("botLook.noHeadwear"),
    noFace: t("botLook.noFace"),
    noTool: t("botLook.noTool"),
    characters: {
      Loa: t("botLook.characters.Loa"),
      Reviewer: t("botLook.characters.Reviewer"),
      Researcher: t("botLook.characters.Researcher"),
      Ops: t("botLook.characters.Ops"),
      Writer: t("botLook.characters.Writer"),
      Guide: t("botLook.characters.Guide"),
    },
    colors: {
      indigo: t("botLook.colors.indigo"),
      amber: t("botLook.colors.amber"),
      teal: t("botLook.colors.teal"),
      orange: t("botLook.colors.orange"),
      rose: t("botLook.colors.rose"),
      lime: t("botLook.colors.lime"),
    },
    heads: {
      headset: t("botLook.heads.headset"),
      hardhat: t("botLook.heads.hardhat"),
      cap: t("botLook.heads.cap"),
      beanie: t("botLook.heads.beanie"),
      antenna: t("botLook.heads.antenna"),
    },
    faces: {
      glasses: t("botLook.faces.glasses"),
    },
    tools: {
      clipboard: t("botLook.tools.clipboard"),
      magnifier: t("botLook.tools.magnifier"),
      wrench: t("botLook.tools.wrench"),
      pencil: t("botLook.tools.pencil"),
    },
  };
}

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
  const words = useBotLookWords();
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
      <BotLookPicker value={draft} onChange={setDraft} words={words} />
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
