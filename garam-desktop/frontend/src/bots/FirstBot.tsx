import { useHanded } from "@garam/design/hooks/use-handed";
import { BotAvatar } from "@garam/design/components/bot-avatar";
import { BOT_CHARACTERS } from "@garam/design/lib/bot-look";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { CornerDownLeftIcon } from "lucide-react";
import {
  type FormEvent,
  useContext,
  useMemo,
  useRef,
  useState,
  useCallback,
  useEffect,
} from "react";

import { unready } from "../auth/accounts";
import { BotWorkspaceSignIn } from "./BotWorkspaceSignIn";
import { ClaudeLogin } from "../auth/ClaudeLogin";
import type { Participant } from "../core/hub";
import { useT } from "../i18n";
import { NewBotEngine, noEngine } from "./NewBotEngine";
import { message } from "../lib/message";
import { useDaemonRead } from "../lib/useDaemonRead";
import {
  type Core,
  type Engine,
  ListingState,
  SignInKind,
  StartOutcome,
} from "../core/place";
import { PlaceStateContext, ServiceDown } from "../computer/PlaceState";
import { WorkspaceKind, worksApart } from "./workspaceKind";

// How long a service just started is given to answer the bot made on
// it, and how often it is asked.
const STARTED_WAIT_MS = 15_000;
const STARTED_EVERY_MS = 500;

// The engine a PC's first bot is made on: the first it can run.
const offered = (catalog: Engine[]) =>
  catalog.find((each) => each.installed && !unready(each));

// The first screen of a PC with no bot (ADR-0364, S10·1): the bot's
// face and its name, nothing else. Enter makes it; the bot service is
// started first where it is off, and Claude is signed in to after,
// only where this PC holds no login. What the bot is for and the rest
// are its own screen's, later.
export function FirstBot({
  core,
  created,
  openDevices,
}: {
  // Opens Settings at the devices of remote use, where this build has it
  // and no other PC is connected.
  openDevices?: () => void;
  core: Core;
  created: (bot: Participant) => void;
}) {
  const t = useT();
  const place = useContext(PlaceStateContext);
  const [name, setName] = useHanded("firstBot.name", "");
  // A look drawn at random; the bot's screen changes it.
  const [look] = useHanded(
    "firstBot.look",
    () =>
      BOT_CHARACTERS[Math.floor(Math.random() * BOT_CHARACTERS.length)]!.look,
  );
  const [catalog, setCatalog] = useState<Engine[]>([]);
  const [apart, setApart] = useState(false);
  const readCatalog = useCallback(
    () =>
      core.engines().then((all) => {
        setCatalog(all);
        return all;
      }),
    [core],
  );
  // Read again once the daemon answers, where it did not.
  useDaemonRead(
    useCallback(
      (current: () => boolean) =>
        core.engines().then((all) => {
          if (current()) setCatalog(all);
        }),
      [core],
    ),
  );
  // Where the bot works by default, read once and waited for when Enter
  // is pressed.
  const setup = useMemo(
    () =>
      core.workspaceDefault().then(
        (kind) => {
          setApart(worksApart(kind));
          return kind;
        },
        () => undefined,
      ),
    [core],
  );
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  // The service did not start on its own: its screen says why and
  // offers what is left.
  const [serviceDown, setServiceDown] = useState(false);
  // The bot made, and the step after it, if one is left.
  const [made, setMade] = useHanded<Participant>("firstBot.made");
  const [step, setStep] = useHanded<"claude" | "workspace">("firstBot.step");
  // Whether the Claude sign-in was seen to be needed, so its end is
  // told apart from its first, unread answer.
  const needed = useRef(false);
  // Enter was pressed with every engine still to fetch: the bot is made
  // once one is there (ADR-0502).
  const [wanted, setWanted] = useHanded("firstBot.wanted", false);
  const [fetching, setFetching] = useState<string[]>([]);
  const onFetching = useCallback(
    (id: string, is: boolean) =>
      setFetching((all) => [
        ...all.filter((one) => one !== id),
        ...(is ? [id] : []),
      ]),
    [],
  );

  // The bot, made once the service answers; a service just started is
  // given a little while to.
  const make = async (engine: Engine | undefined, started: boolean) => {
    const bot = {
      name: name.trim(),
      // The bot's role and soul are left to its own screen; the daemon
      // gives an empty role its default.
      role: "",
      soul: "",
      harness: engine?.id ?? "",
      internet: null,
      size: "",
      sessionFiles: false,
      look: JSON.stringify(look),
      model: "",
      workerModel: "",
      workspaceKind: WorkspaceKind.$zero,
    };
    const until = Date.now() + (started ? STARTED_WAIT_MS : 0);
    for (;;) {
      try {
        return await core.createBot(bot);
      } catch (error) {
        if (Date.now() >= until) throw error;
        await new Promise((done) => setTimeout(done, STARTED_EVERY_MS));
      }
    }
  };

  // What follows the bot made: the sign-in it waits for, if any.
  const after = async (
    bot: Participant,
    engine: Engine | undefined,
    workspace: WorkspaceKind | undefined,
  ) => {
    const signsInHere =
      !engine || engine.signIn.kind === SignInKind.SignInPlace;
    if (signsInHere && worksApart(workspace) && engine?.id === "claude-code") {
      setMade(bot);
      setStep("workspace");
      return;
    }
    if (!signsInHere) {
      created(bot);
      return;
    }
    const answer = await core.login().catch(() => undefined);
    const state = answer?.state === "read" ? answer.login?.state : undefined;
    if (
      state === "missing" ||
      state === "expired" ||
      state === "notInstalled"
    ) {
      setMade(bot);
      setStep("claude");
    } else created(bot);
  };

  // Whether the last Enter only ended a Hangul composition: WebKitGTK
  // sends one as the syllable is committed, before the name holds it.
  const composing = useRef(false);
  const submit = (event?: FormEvent) => {
    event?.preventDefault();
    if (composing.current) {
      composing.current = false;
      return;
    }
    if (!name.trim() || busy) return;
    // Nothing is disabled or moved: the cursor stays in the name, so
    // that a second Enter fetches nothing.
    if (!apart && noEngine(catalog) && catalog.some((one) => one.fetched)) {
      setWanted(true);
      return;
    }
    setBusy(true);
    setFailure(undefined);
    setServiceDown(false);
    void (async () => {
      let started = false;
      if (place === ListingState.ListingDown) {
        const answer = await core.startService().catch(() => undefined);
        if (answer?.outcome !== StartOutcome.Started) {
          setServiceDown(true);
          return;
        }
        started = true;
      }
      const workspace = await setup;
      // The catalog as of the last "Check again", asked for where none
      // came: no bot is made without one.
      const all = catalog.length ? catalog : await readCatalog();
      // The card shows what to install.
      if (noEngine(all) && !worksApart(workspace)) return;
      const engine = offered(all);
      await after(await make(engine, started), engine, workspace);
    })()
      .catch((error: unknown) =>
        setFailure(t("newBot.failed", { reason: message(error, t) })),
      )
      .finally(() => setBusy(false));
  };

  // Made only as an engine comes: a name typed later waits for Enter.
  const ready = catalog.length > 0 && !noEngine(catalog);
  const go = useRef(submit);
  go.current = submit;
  useEffect(() => {
    if (!wanted || !ready) return;
    setWanted(false);
    go.current();
  }, [wanted, ready, setWanted]);

  if (made && step === "workspace")
    return (
      <BotWorkspaceSignIn core={core} bot={made} done={() => created(made)} />
    );

  return (
    <div className="flex min-h-[min(34rem,80vh)] flex-col items-center justify-center gap-4 text-center">
      <BotAvatar look={look} size={150} />
      {made && step === "claude" ? (
        <div className="flex w-full max-w-md flex-col gap-3 text-left">
          <h1 className="screen-title text-center">
            {t("firstBot.signIn", { name: made.name })}
          </h1>
          <ClaudeLogin
            core={core}
            choose={(needs) => {
              if (needs) needed.current = true;
              else if (needed.current) created(made);
            }}
          />
          <Button
            variant="ghost"
            className="self-center"
            onClick={() => created(made)}
          >
            {t("firstBot.later")}
          </Button>
        </div>
      ) : (
        <>
          <h1 className="screen-title">{t("firstBot.title")}</h1>
          <form onSubmit={submit} className="relative w-80">
            <Input
              aria-label={t("newBot.name")}
              autoFocus
              value={name}
              disabled={busy}
              onChange={(event) => setName(event.target.value)}
              onKeyDown={(event) => {
                composing.current =
                  event.key === "Enter" &&
                  (event.nativeEvent.isComposing || event.keyCode === 229);
                if (composing.current) event.preventDefault();
              }}
              className="h-11 pr-20 text-base"
            />
            <span
              aria-hidden
              className="pointer-events-none absolute top-1/2 right-3 flex -translate-y-1/2 items-center gap-1 text-xs text-muted-foreground"
            >
              <CornerDownLeftIcon className="size-3.5" />
              Enter
            </span>
          </form>
          <div className="flex w-full max-w-md flex-col items-center gap-3 text-left">
            <NewBotEngine
              port={core}
              kept={
                wanted ? (fetching.length ? "fetching" : "kept") : undefined
              }
              onFetching={onFetching}
              catalog={catalog}
              engine={offered(catalog)}
              apart={apart}
              openLink={core.openLink}
              onCheck={readCatalog}
            />
          </div>
          {busy && (
            <p role="status" className="text-sm text-muted-foreground">
              {place === ListingState.ListingDown
                ? t("place.starting")
                : t("newBot.creating")}
            </p>
          )}
          {failure && (
            <p role="alert" className="text-sm text-danger">
              {failure}
            </p>
          )}
          {serviceDown && (
            <div className="w-full max-w-lg text-left">
              <ServiceDown
                core={core}
                first
                busy={busy}
                detail=""
                retry={() => submit()}
              />
            </div>
          )}
          {openDevices && (
            <Button
              variant="ghost"
              className="font-normal text-muted-foreground"
              onClick={openDevices}
            >
              {t("far.use")}
            </Button>
          )}
        </>
      )}
    </div>
  );
}
