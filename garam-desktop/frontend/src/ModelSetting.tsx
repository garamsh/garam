import { useEffect, useId, useState } from "react";

import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { AskDialog } from "./AskDialog";
import { useT } from "./i18n";
import { message } from "./message";
import type { Bot, BotSettings, Core, Engine } from "./place";

// The owner of the place's own Bot, the one the app may write.
const OWN = "cluster";

// The model a bot runs, and the choice of another among those its
// engine offers. An engine that offers none is left out, so is a bot
// the app may not write when it names no model. A change restarts the
// bot, so it is asked about first.
export function ModelSetting({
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
  const t = useT();
  const { name } = bot;
  const [declared, setDeclared] = useState<BotSettings>();
  const [catalog, setCatalog] = useState<Engine[]>([]);
  const [unread, setUnread] = useState<string>();
  // The model chosen and not yet confirmed or saved; "" is the
  // engine's own, so unset is undefined.
  const [picked, setPicked] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<string>();
  const id = useId();
  const hint = useId();

  useEffect(() => {
    core.readBot(name).then(setDeclared, (error: unknown) => {
      setUnread(message(error));
    });
    core.engines().then(setCatalog, () => setCatalog([]));
  }, [core, name]);

  const save = async (model: string) => {
    setSaving(true);
    setFailure(undefined);
    try {
      await core.setModel(name, model);
      setDeclared(
        declared && {
          ...declared,
          settings: {
            ...declared.settings,
            definition: { ...declared.settings.definition, model },
          },
        },
      );
      setPicked(undefined);
      changed();
    } catch (error) {
      setFailure(t("model.changeFailed", { reason: message(error) }));
    } finally {
      setSaving(false);
    }
  };

  const engine = catalog.find(
    (each) => each.id === declared?.settings.definition.harness,
  );
  const current = declared?.settings.definition.model ?? "";
  const models = engine?.models ?? [];
  const writable =
    declared?.owner === OWN && declared.origin !== Origin.OriginFile;
  const nameOf = (model: string) =>
    model === ""
      ? t("model.engineOwn", { engine: engine?.name ?? t("model.theEngine") })
      : (models.find((each) => each.id === model)?.name ?? model);
  // A model the bot names that the catalog lacks still shows.
  const offered = models.some((each) => each.id === current)
    ? models
    : current
      ? [{ id: current, name: current }, ...models]
      : models;
  const hasChoice = writable && models.length > 0;
  return (
    <>
      {declared && (hasChoice || current !== "") && (
        <div className="flex items-center gap-3 rounded-xl border bg-card px-4 py-3 text-sm">
          {hasChoice ? (
            <div className="flex flex-1 items-center justify-between gap-3">
              <div className="flex flex-col">
                <label htmlFor={id} className="font-semibold">
                  {t("model.label")}
                </label>
                <span id={hint} className="text-xs text-muted-foreground">
                  {t("model.restarts")}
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
                <option value="">{nameOf("")}</option>
                {offered.map((each) => (
                  <option key={each.id} value={each.id}>
                    {each.name}
                  </option>
                ))}
              </select>
            </div>
          ) : (
            <dl className="flex flex-1 justify-between gap-3">
              <dt className="font-semibold">{t("model.label")}</dt>
              <dd>{nameOf(current)}</dd>
            </dl>
          )}
        </div>
      )}
      {unread && (
        <p role="alert" className="text-xs text-danger">
          {t("model.unreadable", { reason: unread })}
        </p>
      )}
      {picked !== undefined && (
        <AskDialog
          bot={bot}
          now={now}
          title={t("model.askTitle", { name, model: nameOf(picked) })}
          action={saving ? t("model.changing") : t("model.change")}
          working={saving}
          failure={failure}
          confirm={() => void save(picked)}
          close={() => setPicked(undefined)}
        >
          <p className="text-sm">{t("model.askBody")}</p>
        </AskDialog>
      )}
    </>
  );
}
