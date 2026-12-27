import { ModelPicker } from "@garam/design/components/model-picker";
import { isFree, modelLabel } from "@garam/design/lib/models";
import { useEffect, useId, useState } from "react";

import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { AskDialog } from "../bots/AskDialog";
import { botModels, usableWith, useModelWords } from "../bots/botModels";
import type { Secret } from "../core/hub";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Bot, BotSettings, Core, Engine } from "../core/place";

// The owner of the place's own Bot, the one the app may write.
const OWN = "cluster";

// The model a bot runs, as its message box names it, and the choice of
// another among those its engine and model key let it use. Where there
// is no choice its name is said alone. A change restarts the bot, so it
// is asked about first.
export function ModelSetting({
  core,
  bot,
  now,
  changed,
  said,
}: {
  core: Pick<Core, "readBot" | "engines" | "secrets" | "setModel">;
  bot: Bot;
  now: number;
  // The Bot was changed: the list is read again.
  changed: () => void;
  // What the bot runs on in words, shown until its settings are read and
  // where it names no model and offers none.
  said?: string;
}) {
  const t = useT();
  const { name } = bot;
  const [declared, setDeclared] = useState<BotSettings>();
  const [catalog, setCatalog] = useState<Engine[]>([]);
  const [secrets, setSecrets] = useState<Secret[]>([]);
  const words = useModelWords();
  const [unread, setUnread] = useState<string>();
  // The model chosen and not yet confirmed or saved; "" is the
  // engine's own, so unset is undefined.
  const [picked, setPicked] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<string>();
  const hint = useId();

  useEffect(() => {
    core.readBot(name).then(setDeclared, (error: unknown) => {
      setUnread(message(error));
    });
    core.engines().then(setCatalog, () => setCatalog([]));
    // Unread, the engine's models are offered: the gateway still holds
    // the key to its own.
    core.secrets().then(setSecrets, () => setSecrets([]));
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
  const models = botModels(engine, secrets, name);
  // A free model is not said to be gone where opencode has not said which
  // it has.
  const unsure =
    isFree(current) && !engine?.keylessKnown && !models.ids.includes(current);
  const ids = usableWith(
    unsure ? [...models.ids, current] : models.ids,
    declared?.settings.definition.workerModel ?? "",
  );
  const writable =
    declared?.owner === OWN && declared.origin !== Origin.OriginFile;
  const own = t("model.engineOwn", {
    engine: engine?.name ?? t("model.theEngine"),
  });
  const nameOf = (model: string) =>
    model === "" ? own : modelLabel(model).name;
  const hasChoice = writable && ids.length > 0;
  return (
    <>
      {hasChoice ? (
        <>
          <span id={hint} className="sr-only">
            {t("model.restarts")}
          </span>
          <ModelPicker
            quiet
            aria-label={t("model.label")}
            aria-describedby={hint}
            models={ids}
            value={current}
            was={current}
            unset={models.named ? undefined : own}
            words={words}
            onChange={(model) => {
              if (model === current) return;
              setFailure(undefined);
              setPicked(model);
            }}
          />
        </>
      ) : (
        <span
          className="truncate"
          title={unread && t("model.unreadable", { reason: unread })}
        >
          {current ? nameOf(current) : said}
        </span>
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
          {isFree(picked) && <p className="text-sm">{t("model.free")}</p>}
        </AskDialog>
      )}
    </>
  );
}
