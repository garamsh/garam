import { Button } from "@garam/design/ui/button";
import { Textarea } from "@garam/design/ui/textarea";
import { useEffect, useState } from "react";

import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { message } from "./message";
import type { Bot, BotSettings, Core } from "./place";

// The owner of the place's own Bot, the one the app may write.
const OWN = "cluster";

// The instructions a bot runs on (its SOUL.md), read and written
// through the place. Saving restarts a running bot.
export function BotInstructions({
  core,
  bot,
  changed,
}: {
  core: Core;
  bot: Bot;
  // The Bot was changed: the list is read again.
  changed: () => void;
}) {
  const { name } = bot;
  const [declared, setDeclared] = useState<BotSettings>();
  const [text, setText] = useState("");
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<string>();

  useEffect(() => {
    core.readBot(name).then(
      (read) => {
        setDeclared(read);
        setText(read.settings.definition.instructions);
      },
      (error: unknown) =>
        setFailure(`Couldn’t read the instructions: ${message(error)}`),
    );
  }, [core, name]);

  const kept = declared?.settings.definition.instructions;
  const writable =
    declared?.owner === OWN && declared.origin !== Origin.OriginFile;
  const save = () => {
    if (!declared) return;
    setSaving(true);
    setFailure(undefined);
    const { settings } = declared;
    const form = {
      ...settings,
      definition: { ...settings.definition, instructions: text },
    };
    core.updateBot(name, form).then(
      () => {
        setDeclared({ ...declared, settings: form });
        setSaving(false);
        changed();
      },
      (error: unknown) => {
        setSaving(false);
        setFailure(`Couldn’t save the instructions: ${message(error)}`);
      },
    );
  };

  return (
    <div className="flex flex-col gap-3">
      <p className="text-xs text-muted-foreground">
        These are the instructions on this PC.
      </p>
      <Textarea
        aria-label="Instructions"
        value={text}
        onChange={(event) => setText(event.target.value)}
        readOnly={!writable}
        disabled={!declared}
        rows={14}
        className="font-mono text-sm"
      />
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {writable && (
        <div className="flex items-center justify-end gap-3">
          {bot.stopping && !saving ? (
            <span className="text-xs text-muted-foreground">
              The bot is pausing, so it can’t be changed now. Start it again
              first, or wait until it has paused.
            </span>
          ) : (
            !bot.stopped && (
              <span className="text-xs text-muted-foreground">
                Saving waits for the bot’s current task, then restarts the bot.
              </span>
            )
          )}
          <Button
            onClick={save}
            disabled={saving || text === kept || (bot.stopping && !saving)}
          >
            {saving ? "Saving…" : "Save"}
          </Button>
        </div>
      )}
    </div>
  );
}
