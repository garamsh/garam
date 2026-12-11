import { useEffect, useId, useState } from "react";

import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { AskDialog } from "./AskDialog";
import { message } from "./message";
import type { Bot, BotSettings, Core } from "./place";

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
// login for. With nothing else to pick, it is only shown. A change
// restarts the bot, so it is asked about first.
export function EngineSetting({
  core,
  bot,
  now,
  changed,
}: {
  core: Core;
  bot: Bot;
  now: number;
  // The Bot was changed: the list is read again.
  changed: () => void;
}) {
  const { name } = bot;
  const [declared, setDeclared] = useState<BotSettings>();
  const [loginEngine, setLoginEngine] = useState<string>();
  const [unread, setUnread] = useState<string>();
  // The engine chosen and not yet confirmed or saved.
  const [picked, setPicked] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<string>();
  const id = useId();
  const hint = useId();

  useEffect(() => {
    core.readBot(name).then(setDeclared, (error: unknown) => {
      setUnread(`Couldn’t read the engine: ${message(error)}`);
    });
    core.login().then(
      (answer) => setLoginEngine(answer.login?.harness),
      // The bot's own engine still shows; there is none to add to it.
      () => setLoginEngine(undefined),
    );
  }, [core, name]);

  const save = async (harness: string) => {
    setSaving(true);
    setFailure(undefined);
    try {
      // Read again, so the write carries what changed since the screen
      // opened.
      const read = await core.readBot(name);
      const settings = {
        ...read.settings,
        definition: { ...read.settings.definition, harness },
      };
      const answer = await core.updateBot(name, settings);
      if (answer.afterCurrentUnsupported) {
        setFailure(TOO_OLD);
      } else {
        setDeclared({ ...read, settings });
        setPicked(undefined);
        changed();
      }
    } catch (error) {
      setFailure(`Couldn’t change the engine: ${message(error)}`);
    } finally {
      setSaving(false);
    }
  };

  const current = declared?.settings.definition.harness;
  const engines = [...new Set([current, loginEngine])].filter(
    (engine): engine is string => Boolean(engine),
  );
  const writable =
    declared?.owner === OWN && declared.origin !== Origin.OriginFile;
  const choosable = writable && engines.length > 1;
  return (
    <>
      {current && (
        <div className="flex items-center gap-3 rounded-xl border bg-card px-4 py-3 text-sm">
          {choosable ? (
            <div className="flex flex-1 items-center justify-between gap-3">
              <div className="flex flex-col">
                <label htmlFor={id} className="font-semibold">
                  Engine
                </label>
                <span id={hint} className="text-xs text-muted-foreground">
                  Changing it restarts the bot and stops its current task.
                </span>
              </div>
              <select
                id={id}
                aria-describedby={hint}
                value={current}
                onChange={(event) => {
                  setFailure(undefined);
                  setPicked(event.target.value);
                }}
                className="h-8 rounded-md border bg-background px-2 text-sm"
              >
                {engines.map((engine) => (
                  <option key={engine} value={engine}>
                    {nameOf(engine)}
                  </option>
                ))}
              </select>
            </div>
          ) : (
            <dl className="flex flex-1 justify-between gap-3">
              <dt className="font-semibold">Engine</dt>
              <dd>{nameOf(current)}</dd>
            </dl>
          )}
        </div>
      )}
      {unread && (
        <p role="alert" className="text-xs text-danger">
          {unread}
        </p>
      )}
      {picked && (
        <AskDialog
          bot={bot}
          now={now}
          title={`Change ${name} to ${nameOf(picked)}?`}
          action={saving ? "Changing…" : "Change engine"}
          working={saving}
          failure={failure}
          confirm={() => void save(picked)}
          close={() => setPicked(undefined)}
        >
          <p className="text-sm">
            {bot.activity.current
              ? "Changing the engine restarts the bot and stops this task."
              : "Changing the engine restarts the bot."}
          </p>
        </AskDialog>
      )}
    </>
  );
}
