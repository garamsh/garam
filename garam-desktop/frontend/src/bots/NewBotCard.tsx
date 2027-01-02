import { useHanded } from "@garam/design/hooks/use-handed";
import { ModelPicker } from "@garam/design/components/model-picker";
import { BOT_CHARACTERS } from "@garam/design/lib/bot-look";
import { isFree } from "@garam/design/lib/models";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { roleOf } from "@garam/design/roles/catalog";
import {
  EMPTY_DRAFT,
  instructionsOf,
  nameOf,
  type RoleDraft,
} from "@garam/design/roles/draft";
import { FormRow, RoleForm } from "@garam/design/roles/form";
import { ChevronDownIcon, ChevronRightIcon } from "lucide-react";
import {
  type FormEvent,
  useCallback,
  useContext,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";

import { setBotKey } from "./botKeys";
import { keysFor, modelsOn, usableWith, useModelWords } from "./botModels";
import { AddKey } from "./AddKey";
import { KeyChoice } from "./KeyChoice";
import { FreeModelNotice } from "../components/FreeModelNotice";
import { NewBotEngine, noEngine } from "./NewBotEngine";
import { BotWorkspaceSignIn } from "./BotWorkspaceSignIn";
import { ClaudeLogin } from "../auth/ClaudeLogin";
import { useDaemonRead } from "../lib/useDaemonRead";
import { useLanguage, useT } from "../i18n";
import { Every, type Participant, type Secret } from "../core/hub";
import type { LibraryCalls } from "../core/skillLibrary";
import { type ConnectorsCore } from "../components/useConnect";
import { message } from "../lib/message";
import {
  type Core,
  type Engine,
  ListingState,
  SignInKind,
} from "../core/place";
import { PlaceStateContext } from "../computer/PlaceState";
import { SIGNS_IN, unready } from "../auth/accounts";
import { WorkspaceKind, worksApart } from "./workspaceKind";
import { giveParts, type Part } from "./madeParts";
import { useRoleChoices } from "./roleChoices";

// The most characters of a bot's role (the Bot declaration's limit).
const PURPOSE_MAX = 256;

// What the person wrote on the card, kept for the run while another
// screen is shown, and dropped once the bot is made or the card is
// cancelled.
const kept: { card: RoleDraft; purpose: string } = {
  card: EMPTY_DRAFT,
  purpose: "",
};
const forgetDraft = () =>
  Object.assign(kept, { card: EMPTY_DRAFT, purpose: "" });

// What a bot is said to be for where the person wrote nothing: its
// role's line, or for a role they wrote the first line of it.
const purposeOf = (draft: RoleDraft, locale: "ko" | "en") => {
  const role = roleOf(draft.role);
  const said =
    role && role.key !== "custom"
      ? role.line[locale]
      : instructionsOf(draft, locale).trim().split("\n")[0]!;
  return Array.from(said).slice(0, PURPOSE_MAX).join("");
};

// The card a bot is made with, past a PC's first (FirstBot): its
// name, what it is for and the rest. cancel is absent where there is
// nothing to go back to.
export function NewBotCard({
  core,
  created,
  openAccounts,
  cancel,
}: {
  core: Core & ConnectorsCore & { library?: LibraryCalls };
  created: (bot: Participant) => void;
  // Opens Settings' AI accounts.
  openAccounts: () => void;
  cancel?: () => void;
}) {
  const [draft, setDraft] = useHanded("newBot.draft", kept.card);
  const [purpose, setPurpose] = useHanded("newBot.purpose", kept.purpose);
  // A look drawn at random; the bot's screen changes it.
  const [look] = useHanded(
    "newBot.look",
    () =>
      BOT_CHARACTERS[Math.floor(Math.random() * BOT_CHARACTERS.length)]!.look,
  );
  const [more, setMore] = useHanded("newBot.more", false);
  const [sites, setSites] = useHanded("newBot.sites", "");
  const [keepsFiles, setKeepsFiles] = useHanded("newBot.keepsFiles", true);
  const [catalog, setCatalog] = useState<Engine[]>([]);
  const [picked, setPicked] = useHanded<string>("newBot.picked");
  const [secrets, setSecrets] = useState<Secret[]>([]);
  // The model key chosen; empty is this PC's account.
  const [pickedKey, setPickedKey] = useHanded("newBot.key", "");
  // A bot made whose key was not given, which Create gives again. All
  // else about it is made, so the key alone is still chosen.
  const [unkeyed, setUnkeyed] = useHanded<Participant>("newBot.unkeyed");
  // The model chosen; empty is the engine's own.
  const [model, setModel] = useHanded("newBot.model", "");
  // The model its tasks run on; empty is the bot's own.
  const [workerModel, setWorkerModel] = useHanded("newBot.workerModel", "");
  const t = useT();
  const place = useContext(PlaceStateContext);
  const [needsSignIn, setNeedsSignIn] = useState(false);
  // Where a new bot works by default; a bot that works apart from the PC
  // signs in to Claude there, after it is made.
  const [workspace, setWorkspace] =
    useHanded<WorkspaceKind>("newBot.workspace");
  // The bot just made, whose workspace is signed in before the card ends.
  const [made, setMade] = useHanded<Participant>("newBot.made");
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  // Set as Create is pressed, before the page is drawn again.
  const making = useRef(false);
  const { spoken } = useLanguage();
  const offers = useRoleChoices({
    core,
    draft,
    change: (next) => setDraft((kept.card = next)),
  });
  const name = nameOf(draft, spoken).trim();
  const instructions = instructionsOf(draft, spoken).trim();
  // The fields name their form rather than sit in it: the Claude
  // sign-in between them has a form of its own.
  const form = useId();
  const readCatalog = useCallback(
    () =>
      core.engines().then(setCatalog, () => {
        setCatalog([]);
        return false;
      }),
    [core],
  );
  useDaemonRead(readCatalog);
  useEffect(() => {
    core.secrets().then(setSecrets, () => setSecrets([]));
  }, [core]);
  // Only an engine this PC holds is listed; with one, there is no
  // choice.
  const engines = catalog.filter((each) => each.installed);
  // The engine picked, else the first a bot can be made on, which the
  // catalog lists the core's default before. With none, the core
  // decides.
  const offered = engines.filter((each) => !unready(each));
  const engine = offered.find((each) => each.id === picked) ?? offered[0];
  const words = useModelWords();
  useEffect(() => {
    core.workspaceDefault().then(setWorkspace, () => setWorkspace(undefined));
  }, [core]);
  const signsInHere = !engine || engine.signIn.kind === SignInKind.SignInPlace;
  const inWorkspace = worksApart(workspace);
  // The place's own sign-in is for a bot that works on this PC; one in
  // its own workspace signs in there.
  const signsInWorkspace =
    signsInHere && inWorkspace && engine?.id === "claude-code";
  const lacksEngine = !inWorkspace && noEngine(catalog);
  // A bot that works apart from the PC is given no key here.
  // Of a bot already made, the keys that allow the models it has.
  const keys = inWorkspace
    ? []
    : keysFor(engine?.id, secrets).filter((each) => {
        if (!unkeyed) return true;
        const of = modelsOn(engine, [each]);
        const has = [model, workerModel || model].filter(Boolean);
        return !of.named || has.every((one) => of.ids.includes(one));
      });
  const key = keys.find((each) => each.id === pickedKey);
  const { ids: models, named } = modelsOn(engine, key ? [key] : []);
  // A key that allows one model leaves nothing to choose.
  const only = named && key && models.length === 1 ? models[0] : "";
  const chosenModel = model || only;
  const lacksKey =
    !inWorkspace &&
    !keys.length &&
    (engine?.signIn.kind === SignInKind.SignInKey ||
      (engine?.id === "claude-code" && needsSignIn));
  // Why Create is off, absent where it is on.
  const missing =
    place === ListingState.ListingDown
      ? t("newBot.needsService")
      : lacksEngine
        ? t("newBot.needsEngine")
        : !draft.role
          ? t("newBot.needsRole")
          : !name || !instructions
            ? t("newBot.needsName")
            : signsInHere && !signsInWorkspace && needsSignIn && !key
              ? t("newBot.needsSignIn")
              : named && !chosenModel
                ? t("newBot.needsModel")
                : undefined;
  // Said under the name's field. A bot being made, or made, holds the
  // name itself.
  const taken = !busy && !unkeyed && offers.names.includes(name);
  const ready = missing === undefined && !taken;
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (!ready || making.current) return;
    making.current = true;
    setBusy(true);
    setFailure(undefined);
    const others = sites.split(/[\s,]+/).filter(Boolean);
    const own = engine?.hosts ?? [];
    // Only what the person selected, of what is offered now.
    const parts = (bot: string): Part[] => {
      const automation = draft.automation
        ? roleOf(draft.role)?.automation
        : undefined;
      return [
        ...offers.chosen(bot),
        ...(automation
          ? [
              {
                name: t("newBot.automation"),
                give: async () =>
                  core.createAutomation({
                    spec: {
                      bot,
                      schedule: {
                        every: Every.EveryWeek,
                        interval: 0,
                        at: automation.at,
                        days: automation.days,
                      },
                      on: true,
                      when: { scope: "org", senders: null, contains: null },
                      allow: await offers.allow(bot),
                    },
                    instruction: automation.task[spoken],
                  }),
              },
            ]
          : []),
      ];
    };
    const make = async () => {
      let bot = unkeyed;
      try {
        bot ??= await core.createBot({
          name,
          role: purpose.trim() || purposeOf(draft, spoken),
          soul: instructions,
          harness: engine?.id ?? "",
          internet: others.length ? [...new Set([...own, ...others])] : null,
          size: "",
          sessionFiles: !keepsFiles,
          look: JSON.stringify(look),
          model: chosenModel,
          workerModel,
          workspaceKind: WorkspaceKind.$zero,
        });
        // A give that failed may have been kept, so a second try reads
        // what the bot holds, the account chosen too.
        if (unkeyed || key) {
          const held = unkeyed ? await core.secrets() : [];
          await setBotKey(core, bot.id, engine?.id ?? "", held, key);
        }
      } catch (error) {
        setUnkeyed(bot);
        const failed = bot ? "key.notGiven" : "newBot.failed";
        setFailure(t(failed, { reason: message(error, t) }));
        making.current = false;
        setBusy(false);
        return;
      }
      await giveParts(bot.id, parts(bot.id));
      setUnkeyed(undefined);
      forgetDraft();
      if (signsInWorkspace) setMade(bot);
      else created(bot);
    };
    void make();
  };
  if (made) {
    return (
      <BotWorkspaceSignIn core={core} bot={made} done={() => created(made)} />
    );
  }
  const locked = !!unkeyed;
  const Chevron = more ? ChevronDownIcon : ChevronRightIcon;
  const giveUp = () => {
    forgetDraft();
    cancel?.();
  };
  const account = (
    <>
      <NewBotEngine
        port={core}
        catalog={catalog}
        engine={engine}
        apart={inWorkspace}
        openLink={core.openLink}
        onCheck={readCatalog}
      />
      {!lacksEngine && engine && keys.length > 0 && (
        <KeyChoice
          engine={engine.id}
          keys={keys}
          value={key?.id ?? ""}
          onChange={(id) => {
            setPickedKey(id);
            if (unkeyed) return;
            // The key decides which models there are.
            setModel("");
            setWorkerModel("");
          }}
        />
      )}
      {lacksEngine ? null : signsInWorkspace ? (
        <p className="text-sm text-muted-foreground">{t("botSignIn.after")}</p>
      ) : signsInHere && !key ? (
        <ClaudeLogin core={core} choose={setNeedsSignIn} />
      ) : key || named ? (
        <>
          {!isFree(chosenModel) && !key && (
            <p className="text-sm text-muted-foreground">
              {t("newBot.runsOnKey", { engine: engine!.name })}
            </p>
          )}
          {isFree(chosenModel) && <FreeModelNotice />}
        </>
      ) : // A bot that works apart from the PC uses no login of it.
      inWorkspace ? null : SIGNS_IN.includes(engine.id) ? (
        <div className="flex flex-col gap-2">
          <p className="text-sm text-muted-foreground">
            {t("newBot.accountLogin", { engine: engine.name })}
          </p>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="self-start"
            onClick={openAccounts}
          >
            {t("newBot.openAccounts")}
          </Button>
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">
          {t("newBot.engineLogin", {
            command: engine.signIn.command,
            engine: engine.name,
          })}
        </p>
      )}
      {!lacksEngine && lacksKey && <AddKey />}
    </>
  );
  return (
    <div className="flex flex-col gap-3.5">
      {/* Hidden, so that it takes no gap of its own. */}
      <form id={form} onSubmit={submit} className="hidden" />
      {/* Create stays in sight at the window's top. */}
      <div className="sticky -top-8 z-10 -my-2 flex flex-col gap-1.5 bg-background py-2">
        <nav className="flex items-center gap-1.5 text-sm text-muted-foreground">
          <span>{t("menu.mybots")}</span>
          <ChevronRightIcon aria-hidden className="size-3.5" />
          <span>{t("newBot.titleNew")}</span>
        </nav>
        <div className="flex flex-wrap items-center justify-end gap-2">
          <h1 className="screen-title mr-auto leading-8.5">
            {t("newBot.titleNew")}
          </h1>
          {missing && !busy && (
            <p className="text-xs text-muted-foreground">{missing}</p>
          )}
          {cancel && (
            <Button
              type="button"
              variant="outline"
              size="lg"
              className="px-3.5"
              onClick={giveUp}
              disabled={busy}
            >
              {t("newBot.cancel")}
            </Button>
          )}
          <Button
            type="submit"
            form={form}
            size="lg"
            className="px-3.5 font-semibold"
            disabled={busy || !ready}
          >
            {busy ? t("newBot.creating") : t("newBot.create")}
          </Button>
        </div>
      </div>
      {failure && (
        <p role="alert" className="text-sm text-danger">
          {failure}
        </p>
      )}
      <RoleForm
        locale={spoken}
        words={offers.words}
        draft={draft}
        change={(next) => setDraft((kept.card = next))}
        connectors={offers.connectors}
        automationNote={offers.note}
        skills={offers.skills}
        automation
        nameError={taken ? t("newBot.nameTaken") : undefined}
        form={form}
        locked={locked}
      >
        <FormRow label={t("newBot.aiAccount")}>{account}</FormRow>
        {models.length > 0 && (
          <FormRow
            label={t("newBot.model")}
            htmlFor={`${form}-model`}
            disabled={locked}
          >
            <ModelPicker
              id={`${form}-model`}
              models={models}
              value={chosenModel}
              unset={
                named
                  ? undefined
                  : t("newBot.modelOwn", { engine: engine?.name ?? "" })
              }
              words={words}
              onChange={(chosen) => {
                setModel(chosen);
                if (!usableWith([workerModel], chosen).length)
                  setWorkerModel("");
              }}
            />
          </FormRow>
        )}
        <FormRow disabled={locked}>
          <Button
            type="button"
            variant="ghost"
            className="-ml-2 self-start font-normal"
            aria-expanded={more}
            onClick={() => setMore(!more)}
          >
            <Chevron aria-hidden />
            {t("newBot.more")}
          </Button>
          {more && (
            <div className="flex w-full max-w-md flex-col gap-4">
              <label className="flex flex-col gap-1.5 text-sm font-medium">
                {t("newBot.purpose")}
                <Input
                  form={form}
                  value={purpose}
                  maxLength={PURPOSE_MAX}
                  onChange={(event) =>
                    setPurpose((kept.purpose = event.target.value))
                  }
                  placeholder={purposeOf(draft, spoken)}
                  className="font-normal"
                />
              </label>
              {engines.length > 1 && (
                <label className="flex flex-col gap-1.5 text-sm font-medium">
                  {t("newBot.engine")}
                  <select
                    value={engine?.id}
                    onChange={(event) => {
                      setPicked(event.target.value);
                      setPickedKey("");
                      // A model is one engine's name.
                      setModel("");
                      setWorkerModel("");
                    }}
                    className="h-9 rounded-md border bg-background px-2 text-sm font-normal"
                  >
                    {engines.map((each) => (
                      <option
                        key={each.id}
                        value={each.id}
                        disabled={unready(each)}
                      >
                        {unready(each)
                          ? t("engine.option", {
                              engine: each.name,
                              lack: t("engine.preparing"),
                            })
                          : each.name}
                      </option>
                    ))}
                  </select>
                </label>
              )}
              {models.length > 0 && (
                <div className="flex flex-col gap-1.5 text-sm font-medium">
                  <label htmlFor={`${form}-workerModel`}>
                    {t("newBot.workerModel")}
                  </label>
                  <ModelPicker
                    id={`${form}-workerModel`}
                    models={usableWith(models, chosenModel)}
                    value={workerModel}
                    unset={t("newBot.workerModelSame")}
                    words={words}
                    onChange={setWorkerModel}
                  />
                </div>
              )}
              <label className="flex flex-col gap-1.5 text-sm font-medium">
                {t("newBot.sites")}
                <Textarea
                  form={form}
                  value={sites}
                  onChange={(event) => setSites(event.target.value)}
                  placeholder="github.com"
                  spellCheck={false}
                  className="min-h-16 font-normal"
                />
              </label>
              <label className="flex items-center gap-2 text-sm font-medium">
                <input
                  type="checkbox"
                  checked={keepsFiles}
                  onChange={(event) => setKeepsFiles(event.target.checked)}
                  className="size-4 accent-primary"
                />
                {t("newBot.keepFiles")}
              </label>
            </div>
          )}
        </FormRow>
      </RoleForm>
      {offers.said}
    </div>
  );
}
