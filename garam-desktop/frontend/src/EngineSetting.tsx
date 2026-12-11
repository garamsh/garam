import { useEffect, useState } from "react";

import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { message } from "./message";
import type { BotSettings, Core } from "./place";

// The names engines go by, by the core's id. An id with none shows as
// it is.
const NAMES: Record<string, string> = { "claude-code": "Claude Code" };

const nameOf = (engine: string) => NAMES[engine] ?? engine;

// The owner of the place's own Bot, the one the app may write.
const OWN = "cluster";

const TOO_OLD =
  "The garam bot service on this PC is too old to change the engine. Update it, then try again.";

// The engine a bot runs on, and the choice of another. What it can be
// changed to is what the core reports: the engine the place keeps a
// login for. With nothing else to pick, it is only shown.
export function EngineSetting({
  core,
  name,
  changed,
}: {
  core: Core;
  name: string;
  // The Bot was changed: the list is read again.
  changed: () => void;
}) {
  const [bot, setBot] = useState<BotSettings>();
  const [signedIn, setSignedIn] = useState<string>();
  const [saving, setSaving] = useState<string>();
  const [failure, setFailure] = useState<string>();

  useEffect(() => {
    core.readBot(name).then(setBot, (error: unknown) => {
      setFailure(`Couldn’t read the engine: ${message(error)}`);
    });
    core.login().then(
      (answer) => setSignedIn(answer.login?.harness),
      // The bot's own engine still shows; there is none to add to it.
      () => setSignedIn(undefined),
    );
  }, [core, name]);

  const save = async (harness: string) => {
    setSaving(harness);
    setFailure(undefined);
    try {
      // Read again, so the write carries what changed since the screen
      // opened.
      const { settings } = await core.readBot(name);
      const answer = await core.updateBot(name, {
        ...settings,
        definition: { ...settings.definition, harness },
      });
      if (answer.afterCurrentUnsupported) {
        setFailure(TOO_OLD);
      } else {
        setBot(await core.readBot(name));
        changed();
      }
    } catch (error) {
      setFailure(`Couldn’t change the engine: ${message(error)}`);
    } finally {
      setSaving(undefined);
    }
  };

  const current = bot?.settings.definition.harness;
  const engines = [...new Set([current, signedIn])].filter(
    (engine): engine is string => Boolean(engine),
  );
  const writable = bot?.owner === OWN && bot.origin !== Origin.OriginFile;
  const choosable = writable && engines.length > 1;
  return (
    <>
      {current && (
        <div className="flex items-center gap-3 rounded-xl border bg-card px-4 py-3 text-sm">
          {choosable ? (
            <label className="flex flex-1 items-center justify-between gap-3">
              <span className="flex flex-col">
                <span className="font-semibold">Engine</span>
                <span className="text-xs text-muted-foreground">
                  Changes after the current task.
                </span>
              </span>
              <select
                value={saving ?? current}
                disabled={saving !== undefined}
                onChange={(event) => void save(event.target.value)}
                className="h-8 rounded-md border bg-background px-2 text-sm"
              >
                {engines.map((engine) => (
                  <option key={engine} value={engine}>
                    {nameOf(engine)}
                  </option>
                ))}
              </select>
            </label>
          ) : (
            <dl className="flex flex-1 justify-between gap-3">
              <dt className="font-semibold">Engine</dt>
              <dd>{nameOf(current)}</dd>
            </dl>
          )}
        </div>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </>
  );
}
