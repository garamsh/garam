import { useCallback, useEffect, useState } from "react";

import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Secret } from "../core/hub";
import type { Bot, BotSettings, Core } from "../core/place";
import { AddKey } from "./AddKey";
import { setBotKey } from "./botKeys";
import { keysFor, keysOf } from "./botModels";
import { KeyChoice, onAccount } from "./KeyChoice";

// The owner of the place's own Bot, the one the app may write.
const OWN = "cluster";

// What a bot of this PC pays its model with: the account, or one of the
// owner's model keys. Only a choice made here changes it.
export function KeySetting({ core, bot }: { core: Core; bot: Bot }) {
  const t = useT();
  const { name } = bot;
  const [declared, setDeclared] = useState<BotSettings>();
  const [secrets, setSecrets] = useState<Secret[]>();
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<string>();
  const read = useCallback(
    () => core.secrets().then(setSecrets, () => setSecrets(undefined)),
    [core],
  );
  useEffect(() => {
    // The engine's row says why a bot could not be read.
    core.readBot(name).then(setDeclared, () => {});
    void read();
  }, [core, name, read]);

  const engine = declared?.settings.definition.harness ?? bot.harness ?? "";
  const writable =
    declared?.owner === OWN && declared.origin !== Origin.OriginFile;
  const takesKeys = onAccount(engine) || engine === "opencode";
  if (!secrets || !writable || !takesKeys) return null;
  const keys = keysFor(engine, secrets);
  const held = keysOf(engine, secrets, name)[0];
  const choose = async (id: string) => {
    setSaving(true);
    setFailure(undefined);
    try {
      const key = keys.find((each) => each.id === id);
      await setBotKey(core, name, engine, secrets, key);
    } catch (error) {
      setFailure(t("key.failed", { reason: message(error, t) }));
    }
    await read();
    setSaving(false);
  };
  return (
    <div className="flex flex-col gap-2 rounded-xl border bg-card px-4 py-3 text-sm">
      {keys.length > 0 ? (
        <KeyChoice
          engine={engine}
          keys={keys}
          value={held?.id ?? ""}
          disabled={saving}
          onChange={(id) => void choose(id)}
        />
      ) : (
        <AddKey />
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </div>
  );
}
