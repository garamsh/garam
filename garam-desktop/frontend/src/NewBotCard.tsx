import { BotLookPicker } from "@garam/design/components/bot-look-picker";
import { BOT_CHARACTERS } from "@garam/design/lib/bot-look";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { ChevronDownIcon, ChevronRightIcon } from "lucide-react";
import { type FormEvent, useEffect, useId, useState } from "react";

import { BotWorkspaceSignIn } from "./BotWorkspaceSignIn";
import { ClaudeLogin } from "./ClaudeLogin";
import { useT } from "./i18n";
import type { Participant } from "./hub";
import { message } from "./message";
import {
  type Core,
  type DaemonEngineLogin,
  type Engine,
  EngineLoginOutcome,
  SignInKind,
} from "./place";
import { WorkspaceKind } from "./workspaceKind";

// The most characters of a bot's role (the Bot declaration's limit).
const PURPOSE_MAX = 256;

// The engines whose login on this PC the daemon takes through
// `garam-bot engine-login import` (garam-bot ADR 0089).
const IMPORTS_LOGIN = new Set(["codex", "opencode"]);

// The short card a bot is made with: the first one on a PC, and every
// later one. cancel is absent where there is nothing to go back to.
export function NewBotCard({
  core,
  first,
  created,
  cancel,
}: {
  core: Core;
  // The personal assistant of a PC that has no bot yet.
  first?: boolean;
  created: (bot: Participant) => void;
  cancel?: () => void;
}) {
  const [name, setName] = useState("");
  const [purpose, setPurpose] = useState("");
  const [note, setNote] = useState("");
  const [look, setLook] = useState(
    () =>
      BOT_CHARACTERS[Math.floor(Math.random() * BOT_CHARACTERS.length)]!.look,
  );
  const [more, setMore] = useState(false);
  const [sites, setSites] = useState("");
  const [keepsFiles, setKeepsFiles] = useState(true);
  const [engines, setEngines] = useState<Engine[]>([]);
  const [picked, setPicked] = useState<string>();
  // The model chosen; empty is the engine's own.
  const [model, setModel] = useState("");
  // The model its tasks run on; empty is the bot's own.
  const [workerModel, setWorkerModel] = useState("");
  const t = useT();
  const [needsSignIn, setNeedsSignIn] = useState(false);
  // Where a new bot works by default; a bot of a container or a mvmd
  // machine signs in to Claude there, after it is made.
  const [workspace, setWorkspace] = useState<WorkspaceKind>();
  // The bot just made, whose workspace is signed in before the card ends.
  const [made, setMade] = useState<Participant>();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  // The fields name their form rather than sit in it: the Claude
  // sign-in between them has a form of its own.
  const form = useId();
  // Only an engine this PC holds is offered; with one, there is no
  // choice.
  useEffect(() => {
    core.engines().then(
      (all) => setEngines(all.filter((each) => each.installed)),
      () => setEngines([]),
    );
  }, [core]);
  // The engine picked, else the first the PC holds, which the catalog
  // lists the core's default before. With none, the core decides.
  const engine = engines.find((each) => each.id === picked) ?? engines[0];
  const models = engine?.models ?? [];
  useEffect(() => {
    core.workspaceDefault().then(setWorkspace, () => setWorkspace(undefined));
  }, [core]);
  const signsInHere = !engine || engine.signIn.kind === SignInKind.SignInPlace;
  const inWorkspace =
    workspace === WorkspaceKind.KindContainer ||
    workspace === WorkspaceKind.KindMvmd;
  // The place's own sign-in is for a bot that works on this PC; one in
  // its own workspace signs in there.
  const signsInWorkspace =
    signsInHere && inWorkspace && engine?.id === "claude-code";
  const ready =
    name.trim() &&
    purpose.trim() &&
    !(signsInHere && !signsInWorkspace && needsSignIn);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (!ready || busy) return;
    setBusy(true);
    setFailure(undefined);
    const others = sites.split(/[\s,]+/).filter(Boolean);
    const own = engine?.hosts ?? [];
    core
      .createBot({
        name,
        role: purpose.trim(),
        soul: [purpose.trim(), note.trim()].filter(Boolean).join("\n\n"),
        harness: engine?.id ?? "",
        internet: others.length ? [...new Set([...own, ...others])] : null,
        size: "",
        sessionFiles: !keepsFiles,
        look: JSON.stringify(look),
        model,
        workerModel,
        workspaceKind: WorkspaceKind.$zero,
      })
      .then(
        (bot) => (signsInWorkspace ? setMade(bot) : created(bot)),
        (error) => {
          setFailure(t("newBot.failed", { reason: message(error) }));
          setBusy(false);
        },
      );
  };
  if (made) {
    return (
      <BotWorkspaceSignIn core={core} bot={made} done={() => created(made)} />
    );
  }
  const Chevron = more ? ChevronDownIcon : ChevronRightIcon;
  return (
    <div className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">
        {first ? t("newBot.title") : t("newBot.titleNew")}
      </h1>
      <form id={form} onSubmit={submit} />
      <label className="flex flex-col gap-1.5 text-sm font-medium">
        {t("newBot.name")}
        <Input
          form={form}
          autoFocus
          value={name}
          onChange={(event) => setName(event.target.value)}
          className="font-normal"
        />
      </label>
      <label className="flex flex-col gap-1.5 text-sm font-medium">
        {t("newBot.purpose")}
        <Input
          form={form}
          value={purpose}
          maxLength={PURPOSE_MAX}
          onChange={(event) => setPurpose(event.target.value)}
          placeholder={t("newBot.purposeHint")}
          className="font-normal"
        />
      </label>
      <label className="flex flex-col gap-1.5 text-sm font-medium">
        {t("newBot.note")}
        <Textarea
          form={form}
          value={note}
          onChange={(event) => setNote(event.target.value)}
          placeholder={t("newBot.noteHint")}
          className="min-h-20 font-normal"
        />
      </label>
      {signsInWorkspace ? (
        <p className="text-sm text-muted-foreground">{t("botSignIn.after")}</p>
      ) : signsInHere ? (
        <ClaudeLogin core={core} waiting={false} choose={setNeedsSignIn} />
      ) : (
        <div className="flex flex-col gap-2">
          <p className="text-sm text-muted-foreground">
            {t("newBot.engineLogin", {
              command: engine.signIn.command,
              engine: engine.id,
            })}
          </p>
          {IMPORTS_LOGIN.has(engine.id) && (
            <EngineLoginImport key={engine.id} core={core} engine={engine} />
          )}
        </div>
      )}
      <BotLookPicker value={look} onChange={setLook} />
      <Button
        type="button"
        variant="ghost"
        className="self-start"
        aria-expanded={more}
        onClick={() => setMore(!more)}
      >
        {t("newBot.more")}
        <Chevron aria-hidden />
      </Button>
      {more && (
        <div className="flex flex-col gap-4 rounded-xl border bg-card px-4 py-3">
          {engines.length > 1 && (
            <label className="flex flex-col gap-1.5 text-sm font-medium">
              {t("newBot.engine")}
              <select
                value={engine?.id}
                onChange={(event) => {
                  setPicked(event.target.value);
                  // A model is one engine's name.
                  setModel("");
                  setWorkerModel("");
                }}
                className="h-9 rounded-md border bg-background px-2 text-sm font-normal"
              >
                {engines.map((each) => (
                  <option key={each.id} value={each.id}>
                    {each.name}
                  </option>
                ))}
              </select>
            </label>
          )}
          {models.length > 0 && (
            <label className="flex flex-col gap-1.5 text-sm font-medium">
              {t("newBot.model")}
              <select
                value={model}
                onChange={(event) => setModel(event.target.value)}
                className="h-9 rounded-md border bg-background px-2 text-sm font-normal"
              >
                <option value="">
                  {t("newBot.modelOwn", { engine: engine?.name ?? "" })}
                </option>
                {models.map((each) => (
                  <option key={each.id} value={each.id}>
                    {each.name}
                  </option>
                ))}
              </select>
            </label>
          )}
          {models.length > 0 && (
            <label className="flex flex-col gap-1.5 text-sm font-medium">
              {t("newBot.workerModel")}
              <select
                value={workerModel}
                onChange={(event) => setWorkerModel(event.target.value)}
                className="h-9 rounded-md border bg-background px-2 text-sm font-normal"
              >
                <option value="">{t("newBot.workerModelSame")}</option>
                {models.map((each) => (
                  <option key={each.id} value={each.id}>
                    {each.name}
                  </option>
                ))}
              </select>
            </label>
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
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <div className="flex justify-end gap-2">
        {cancel && (
          <Button
            type="button"
            variant="outline"
            onClick={cancel}
            disabled={busy}
          >
            {t("newBot.cancel")}
          </Button>
        )}
        <Button type="submit" form={form} disabled={busy || !ready}>
          {busy
            ? t("newBot.creating")
            : first
              ? t("newBot.createFirst")
              : t("newBot.create")}
        </Button>
      </div>
    </div>
  );
}

// The button that gives the daemon this PC's own login of the engine,
// with one password prompt, and what that came to.
function EngineLoginImport({ core, engine }: { core: Core; engine: Engine }) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [answer, setAnswer] = useState<DaemonEngineLogin>();
  const imported = answer?.outcome === EngineLoginOutcome.EngineLoginImported;
  const ask = () => {
    setBusy(true);
    setAnswer(undefined);
    core.importEngineLogin(engine.id).then(
      (got) => {
        setAnswer(got);
        setBusy(false);
      },
      (error) => {
        setAnswer({
          outcome: EngineLoginOutcome.EngineLoginFailed,
          detail: message(error),
        });
        setBusy(false);
      },
    );
  };
  const said = (() => {
    if (!answer) return undefined;
    switch (answer.outcome) {
      case EngineLoginOutcome.EngineLoginImported:
        return t("newBot.engineImported", { engine: engine.name });
      case EngineLoginOutcome.EngineLoginNone:
        return t("newBot.engineImportNone", {
          engine: engine.name,
          command: engine.signIn.command,
        });
      case EngineLoginOutcome.EngineLoginNoPkexec:
        return t("newBot.engineImportNoPkexec");
      case EngineLoginOutcome.EngineLoginRefused:
        return t("newBot.engineImportRefused");
      default:
        return t("newBot.engineImportFailed", {
          reason: answer.detail || answer.outcome,
        });
    }
  })();
  return (
    <div className="flex flex-col gap-1.5">
      {!imported && (
        <Button
          type="button"
          variant="outline"
          className="self-start"
          disabled={busy}
          onClick={ask}
        >
          {busy
            ? t("newBot.engineImporting")
            : t("newBot.engineImport", { engine: engine.name })}
        </Button>
      )}
      {said && (
        <p
          role={imported ? "status" : "alert"}
          className={
            imported ? "text-xs text-muted-foreground" : "text-xs text-danger"
          }
        >
          {said}
        </p>
      )}
    </div>
  );
}
