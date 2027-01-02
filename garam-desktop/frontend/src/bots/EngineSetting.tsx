import { useId, useState, useCallback } from "react";

import { useDaemonRead } from "../lib/useDaemonRead";
import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { AskDialog } from "./AskDialog";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import {
  type Bot,
  type BotSettings,
  type Core,
  type Engine,
  SignInKind,
  Advice,
} from "../core/place";
import { SIGNS_IN, unready } from "../auth/accounts";
import { unusableKey } from "../auth/EngineInstall";
import { engineCard } from "../engines/card";
import { GetEngine } from "../engines/GetEngine";

// The owner of the place's own Bot, the one the app may write.
const OWN = "cluster";

// What an engine of the catalog still lacks before a bot can run on it.
function lack(engine: Engine, signedIn: boolean): Word | "" {
  if (unready(engine)) return "engine.preparing";
  if (!engine.installed) {
    if (engine.fetched) return "getEngine.needed";
    return engine.elsewhere ? "engine.unusable" : "engine.notInstalled";
  }
  if (engine.signIn.kind === SignInKind.SignInPlace && !signedIn) {
    return "engine.notSignedIn";
  }
  return "";
}

// The engine a bot runs on, and the choice of another among the core's
// catalog, those this PC can run and a bot can be made on. With nothing else to pick, it is only
// shown. A change restarts the bot, so it is asked about first.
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
  const t = useT();
  const { name } = bot;
  const [declared, setDeclared] = useState<BotSettings>();
  const [loginEngine, setLoginEngine] = useState<string>();
  const [catalog, setCatalog] = useState<Engine[]>([]);
  const [unread, setUnread] = useState<string>();
  // The engine chosen and not yet confirmed or saved.
  const [picked, setPicked] = useState<string>();
  const [saving, setSaving] = useState(false);
  // The engine chosen that was fetched here and not yet changed to.
  const [got, setGot] = useState<string>();
  const [failure, setFailure] = useState<string>();
  const id = useId();
  const hint = useId();

  const read = useCallback(
    async (current: () => boolean) => {
      const answered = await Promise.all([
        core.readBot(name).then(
          (bot) => {
            if (!current()) return true;
            setDeclared(bot);
            setUnread(undefined);
            return true;
          },
          (error: unknown) => {
            if (current()) setUnread(message(error));
            return false;
          },
        ),
        // Without the catalog the bot's own engine still shows.
        core.engines().then(
          (list) => {
            if (current()) setCatalog(list);
            return true;
          },
          () => {
            if (current()) setCatalog([]);
            return false;
          },
        ),
        // The bot's own engine still shows; there is none to add to it.
        core.login().then(
          (answer) => {
            if (current()) setLoginEngine(answer.login?.harness);
            return true;
          },
          () => {
            if (current()) setLoginEngine(undefined);
            return false;
          },
        ),
      ]);
      return answered.every(Boolean);
    },
    [core, name],
  );
  useDaemonRead(read);

  const save = async (harness: string) => {
    setSaving(true);
    setFailure(undefined);
    try {
      // The core changes the bot's engine and the hub's record of it.
      await core.setEngine(name, harness);
      setDeclared(
        declared && {
          ...declared,
          settings: {
            ...declared.settings,
            definition: { ...declared.settings.definition, harness },
          },
        },
      );
      setPicked(undefined);
      changed();
    } catch (error) {
      setFailure(t("engine.changeFailed", { reason: message(error) }));
    } finally {
      setSaving(false);
    }
  };

  const current = declared?.settings.definition.harness;
  const nameOf = (id: string) =>
    catalog.find((engine) => engine.id === id)?.name ?? id;
  // Every engine of the catalog, and the bot's own where the catalog
  // lacks it.
  const engines: Engine[] =
    current && !catalog.some((engine) => engine.id === current)
      ? [
          {
            id: current,
            name: current,
            company: "",
            command: "",
            installed: false,
            missing: [],
            elsewhere: false,
            advice: Advice.AdviceNone,
            fetched: false,
            unfetchable: false,
            signIn: { kind: SignInKind.$zero, command: "" },
            hosts: null,
            models: [],
            keylessKnown: false,
          },
          ...catalog,
        ]
      : catalog;
  const target = engines.find((engine) => engine.id === picked);
  const signIn = target?.signIn;
  const writable =
    declared?.owner === OWN && declared.origin !== Origin.OriginFile;
  // The catalog is this PC's, so it says nothing of a bot run
  // elsewhere.
  const lacked = writable
    ? catalog.find((engine) => engine.id === current && !engine.installed)
    : undefined;
  const choosable = writable && engines.length > 1;
  const reread = () =>
    void core
      .engines()
      .then(setCatalog, (error: unknown) => console.error(error));
  // The engine garam is to fetch before the bot can run on it: the one
  // chosen, and otherwise the bot's own.
  const toGet =
    target?.fetched && (!target.installed || got === target.id)
      ? target
      : !picked && lacked?.fetched
        ? lacked
        : undefined;
  return (
    <>
      {current && (
        <div className="flex items-center gap-3 rounded-xl border bg-card px-4 py-3 text-sm">
          {choosable ? (
            <div className="flex flex-1 flex-wrap items-center justify-between gap-3">
              <div className="flex min-w-40 flex-1 flex-col">
                <label htmlFor={id} className="font-semibold">
                  {t("engine.label")}
                </label>
                <span id={hint} className="text-xs text-muted-foreground">
                  {bot.stopping ? t("engine.pausing") : t("engine.waits")}
                </span>
              </div>
              <select
                id={id}
                aria-describedby={hint}
                disabled={bot.stopping && !saving}
                value={current}
                onChange={(event) => {
                  setFailure(undefined);
                  setPicked(event.target.value);
                }}
                className="h-8 max-w-full rounded-md border bg-background px-2 text-sm"
              >
                {engines.map((engine) => {
                  const missing = lack(engine, loginEngine === engine.id);
                  return (
                    <option
                      key={engine.id}
                      value={engine.id}
                      disabled={
                        ((!engine.installed && !engine.fetched) ||
                          unready(engine)) &&
                        engine.id !== current
                      }
                    >
                      {missing && engine.id !== current
                        ? t("engine.option", {
                            engine: engine.name,
                            lack: t(missing),
                          })
                        : engine.name}
                    </option>
                  );
                })}
              </select>
            </div>
          ) : (
            <dl className="flex flex-1 justify-between gap-3">
              <dt className="font-semibold">{t("engine.label")}</dt>
              <dd>{nameOf(current)}</dd>
            </dl>
          )}
        </div>
      )}
      {lacked && (
        <p role="status" className="text-xs text-danger">
          {t(unusableKey(lacked) ?? "engine.missingHere", {
            engine: lacked.name,
          })}
        </p>
      )}
      {toGet && (
        <GetEngine
          key={toGet.id}
          port={core}
          engine={toGet}
          onInstalled={() => {
            if (toGet.id !== current) setGot(toGet.id);
            reread();
          }}
          after={
            toGet.id === current
              ? undefined
              : {
                  word: "getEngine.doneSwitch",
                  label: t("engine.change"),
                  press: () => setGot(undefined),
                }
          }
          cancel={
            toGet.id === current
              ? undefined
              : () => {
                  setPicked(undefined);
                  setGot(undefined);
                }
          }
          frame={engineCard}
        />
      )}
      {unread && (
        <p role="alert" className="text-xs text-danger">
          {t("engine.unreadable", { reason: unread })}
        </p>
      )}
      {picked && !toGet && (
        <AskDialog
          bot={bot}
          now={now}
          title={t("model.askTitle", { name, model: nameOf(picked) })}
          action={saving ? t("model.changing") : t("engine.change")}
          working={saving}
          failure={failure}
          confirm={() => void save(picked)}
          close={() => setPicked(undefined)}
        >
          <p className="text-sm">
            {bot.activity.current
              ? t("engine.askWaits")
              : t("engine.askRestarts")}
          </p>
          {signIn?.kind === SignInKind.SignInPlace &&
            loginEngine !== picked && (
              <p className="text-xs text-muted-foreground">
                {t("engine.signInFirst", { engine: target?.name ?? "" })}
              </p>
            )}
          {signIn?.kind === SignInKind.SignInKey && (
            <p className="text-xs text-muted-foreground">
              {t("engine.runsOnKey", { engine: target?.name ?? "" })}
            </p>
          )}
          {signIn?.kind === SignInKind.SignInCommand && (
            <p className="text-xs text-muted-foreground">
              {SIGNS_IN.includes(picked) ? (
                t("engine.signInSettings", { engine: target?.name ?? "" })
              ) : (
                <>
                  {t("engine.signInWith")} <code>{signIn.command}</code>
                  {t("engine.onThisPc")}
                </>
              )}
            </p>
          )}
        </AskDialog>
      )}
    </>
  );
}
