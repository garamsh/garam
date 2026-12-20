import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { BOT_STATUS, type StatusTone } from "@garam/design/lib/bot-status";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { BotIcon } from "lucide-react";
import { type FormEvent, useCallback, useState } from "react";

import { BotScreen } from "./BotScreen";
import { Conversation } from "./Conversation";
import { BotUsage } from "./BotUsage";
import { EmptyPane } from "./EmptyPane";
import { HubAvatar } from "./HubAvatar";
import { WorkspaceKindChoice } from "./WorkspaceKindChoice";
import {
  type Availability,
  AvailabilityStatus,
  type ChatBot,
  Kind,
} from "./hub";
import { useT } from "./i18n";
import { InColumn } from "./ListColumn";
import { message } from "./message";
import type { Word } from "./messages.en";
import type { Bot, Core } from "./place";
import { type Registration, RegistrationState } from "./registeredBots";
import type { Undoable } from "./Toast";
import { useRead } from "./useRead";
import { usePolled } from "./usePolled";

// The bots an organization has with this PC: the registered bots it
// lists and the offers that wait for an administrator (ADR-0251,
// ADR-0258), and the bots it placed on its clusters that the person may
// chat with (ADR-0303), each in the state garam judges it in, whose
// detail is its chat, as the console's Bots opens one. Only the owner starts a registration: the organization
// asks for none (ADR-0335). Offering a bot is the header's action. An
// active registration's detail holds the bot's own screen, the one the
// You space shows (ADR-0273): its chat, its work and its settings.
export function OrgBots({
  core,
  org,
  offering,
  setOffering,
  bots,
  botsChanged,
  paused,
}: {
  core: Core;
  org: { id: string; name: string };
  offering: boolean;
  setOffering: (offering: boolean) => void;
  // The bots of this PC as the shell last read them, absent while it
  // has none to show.
  bots?: Bot[];
  // A bot of this PC was changed: the shell reads its list again.
  botsChanged: () => void;
  // A bot was paused: the shell offers to take it back.
  paused: (done: Undoable) => void;
}) {
  const t = useT();
  const read = useCallback(async () => {
    // What the organization last answered, then what is there to read.
    await core.refreshRegistrations().catch(() => {});
    return await core.registrations();
  }, [core]);
  const { data, failure, refresh } = usePolled(read);
  const readPlaced = useCallback(async () => {
    const list = await core.chatBots(org.id);
    return await Promise.all(
      list.map(async (bot) => ({
        bot,
        // A state garam did not answer is one not checked, as the
        // console says it.
        state: await core
          .chatBotAvailability(bot)
          .then(availabilityState, (): PlacedState => "notChecked"),
      })),
    );
  }, [core, org.id]);
  const placed = useRead(readPlaced);
  const [selected, setSelected] = useState<string>();
  const here = (data ?? []).filter(
    (r) =>
      r.organization === org.id && r.state !== RegistrationState.StateEnded,
  );
  const active = here.filter((r) => r.state === RegistrationState.StateActive);
  const waiting = here.filter((r) => r.state !== RegistrationState.StateActive);
  const chosenPlaced = offering
    ? undefined
    : placed.data?.find((one) => one.bot.grn === selected)?.bot;
  const chosen =
    offering || chosenPlaced
      ? undefined
      : (here.find((r) => r.id === selected) ?? here[0]);
  const clusterBot =
    offering || chosen ? chosenPlaced : (chosenPlaced ?? placed.data?.[0]?.bot);
  // The bots registrations made: not the owner's to offer.
  const taken = (data ?? []).map((r) => r.bot).filter(Boolean);
  const choose = (id: string) => {
    setOffering(false);
    setSelected(id);
  };
  const done = () => {
    refresh();
    botsChanged();
  };
  // An active registration of a bot this PC holds is shown with the
  // bot's screen under it.
  const embedded =
    !offering && chosen?.state === RegistrationState.StateActive
      ? chosen.bot
      : "";
  const top = (
    <>
      <BotUsage core={core} org={org.id} />
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("orgBots.readFailed", { reason: failure })}
        </p>
      )}
      {placed.failure && (
        <p role="alert" className="text-xs text-danger">
          {t("orgBots.clusterFailed", { reason: placed.failure })}
        </p>
      )}
    </>
  );
  return (
    <div className="flex min-h-0 flex-1">
      <InColumn>
        <nav
          aria-label={t("orgBots.list", { name: org.name })}
          className="flex shrink-0 flex-col gap-3"
        >
          <Group
            title={t("orgBots.active", { name: org.name })}
            rows={active.map(row)}
            chosen={chosen?.id}
            choose={choose}
          />
          <Group
            title={t("orgBots.waiting")}
            rows={waiting.map(row)}
            chosen={chosen?.id}
            choose={choose}
          />
          <Group
            title={t("orgBots.cluster")}
            rows={(placed.data ?? []).map(({ bot, state }) => ({
              id: bot.grn,
              name: bot.name,
              avatar: bot.grn,
              where: bot.instanceName,
              word: `orgBots.state.${state}`,
              tone: state === "notChecked" ? "neutral" : BOT_STATUS[state].tone,
            }))}
            chosen={clusterBot?.grn}
            choose={choose}
          />
          {here.length === 0 && !placed.data?.length && (
            <p className="px-2 text-sm text-muted-foreground">
              {t("orgBots.none")}
            </p>
          )}
        </nav>
      </InColumn>
      {clusterBot ? (
        <div className="flex min-w-0 flex-1 flex-col">
          <div className="flex shrink-0 flex-col gap-3 border-b px-6 py-3 empty:hidden">
            {top}
          </div>
          <ClusterChat key={clusterBot.grn} core={core} bot={clusterBot} />
        </div>
      ) : chosen && embedded ? (
        <div className="flex min-w-0 flex-1 flex-col">
          <div className="flex shrink-0 flex-col gap-3 border-b px-6 py-3">
            {top}
            <Card
              key={chosen.id}
              core={core}
              org={org}
              registration={chosen}
              changed={done}
              embedded
            />
          </div>
          <BotScreen
            key={embedded}
            name={embedded}
            bot={bots?.find((bot) => bot.name === embedded)}
            now={Date.now()}
            core={core}
            changed={botsChanged}
            paused={paused}
          />
        </div>
      ) : (
        <div className="flex min-w-0 flex-1 flex-col gap-4 overflow-y-auto p-6">
          {top}
          {offering ? (
            <OfferForm
              core={core}
              org={org}
              taken={taken}
              close={() => setOffering(false)}
              sent={(r) => {
                done();
                setOffering(false);
                setSelected(r.id);
              }}
            />
          ) : chosen ? (
            <Card
              key={chosen.id}
              core={core}
              org={org}
              registration={chosen}
              changed={done}
            />
          ) : (
            <EmptyPane icon={BotIcon} line={t("orgBots.none")} />
          )}
        </div>
      )}
    </div>
  );
}

type Row = {
  id: string;
  name: string;
  avatar: string;
  // The place a bot on a cluster runs on, said after its name.
  where?: string;
  // The state said beside the name, where it is known.
  word?: Word;
  // The colour of the dot before the word, where the state has one.
  tone?: StatusTone;
};

const row = (r: Registration): Row => ({
  id: r.id,
  name: r.name,
  avatar: r.bot || r.slug,
  word: stateWord(r.state),
});

function Group({
  title,
  rows,
  chosen,
  choose,
}: {
  title: string;
  rows: Row[];
  chosen?: string;
  choose: (id: string) => void;
}) {
  const t = useT();
  if (!rows.length) return null;
  return (
    <section className="flex flex-col gap-0.5">
      <h3 className="px-2 text-xs font-semibold text-muted-foreground">
        {title}
      </h3>
      <ul className="flex flex-col gap-0.5">
        {rows.map((r) => (
          <li key={r.id}>
            <button
              type="button"
              onClick={() => choose(r.id)}
              aria-current={r.id === chosen || undefined}
              className={`flex w-full items-center gap-2 min-h-8 rounded-md px-2 py-1 text-left text-sm transition-colors hover:bg-sidebar-accent ${r.id === chosen ? "bg-sidebar-accent font-medium" : ""}`}
            >
              <HubAvatar id={r.avatar} size={20} />
              <span className="min-w-0 flex-1 truncate">
                {r.name}
                {r.where && (
                  <span className="ml-1.5 text-xs text-muted-foreground">
                    {r.where}
                  </span>
                )}
              </span>
              {r.word && (
                <span className="flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground">
                  {r.tone && (
                    <span
                      aria-hidden
                      className={`size-1.5 rounded-full ${DOT[r.tone]}`}
                    />
                  )}
                  {t(r.word)}
                </span>
              )}
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}

// The state of a bot on a cluster, one of the console's
// (`BOT_STATUS`), or not checked where garam did not answer.
type PlacedState = keyof typeof BOT_STATUS | "notChecked";

// The colour of each tone's dot.
const DOT: Record<StatusTone, string> = {
  ok: "bg-ok",
  warn: "bg-warn",
  danger: "bg-danger",
  info: "bg-info",
  accent: "bg-primary",
  neutral: "bg-muted-foreground",
};

// The state of a bot on a cluster from garam's judgement (ADR-0197), as
// the console derives it: its reason is read, never shown.
const STARTING = new Set([
  "Queued",
  "Starting",
  "WaitingForWorkspace",
  "WaitingForGateway",
  "NotReady",
]);
function availabilityState({
  status,
  reason,
}: Availability): keyof typeof BOT_STATUS {
  if (status === AvailabilityStatus.StatusTrue) return "working";
  if (status === AvailabilityStatus.StatusFalse) {
    if (reason === "BotInvalid") return "setupFailed";
    if (reason === "Stopped" || reason === "DiskFull") return "stopped";
    if (STARTING.has(reason)) return "starting";
    return "notResponding";
  }
  if (reason === "PlaceUnreachable") return "placeOffline";
  if (reason === "NotReported") return "noReport";
  return "notResponding";
}

// The chat with a bot on a cluster, which is all of it this PC holds:
// named by the place it runs on, with no files (ADR-0303).
function ClusterChat({ core, bot }: { core: Core; bot: ChatBot }) {
  const [draft, setDraft] = useState("");
  return (
    <Conversation
      core={core}
      other={{
        id: bot.grn,
        kind: Kind.KindBot,
        name: bot.name,
        role: "",
        look: "",
      }}
      draft={draft}
      setDraft={setDraft}
      where={bot.instanceName}
      files={false}
      sent={() => {}}
    />
  );
}

const stateWord = (state: RegistrationState) =>
  state === RegistrationState.StateRequested
    ? "orgBots.state.requested"
    : state === RegistrationState.StateActive
      ? "orgBots.state.active"
      : "orgBots.state.ended";

// One registration: where it stands, and what its owner can do with it.
function Card({
  core,
  org,
  registration: r,
  changed,
  embedded = false,
}: {
  core: Core;
  org: { id: string; name: string };
  registration: Registration;
  changed: () => void;
  // The bot's own screen is under it, with the bot's name and state.
  embedded?: boolean;
}) {
  const t = useT();
  const [asking, setAsking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [working, setWorking] = useState(false);
  const end = () => {
    setWorking(true);
    setFailure(undefined);
    core.endRegistered(r.id).then(
      () => {
        setWorking(false);
        setAsking(false);
        changed();
      },
      (error: unknown) => {
        setFailure(t("orgBots.endFailed", { reason: message(error, t) }));
        setWorking(false);
      },
    );
  };
  return (
    <section
      className={
        embedded ? "flex flex-col gap-2" : "flex max-w-xl flex-col gap-4"
      }
    >
      {!embedded && (
        <div className="flex items-center gap-3">
          <HubAvatar id={r.bot || r.slug} size={40} />
          <div className="min-w-0">
            <h1 className="truncate text-xl font-bold">{r.name}</h1>
            <p className="text-sm text-muted-foreground">
              {t(stateWord(r.state))}
            </p>
          </div>
        </div>
      )}
      {r.state === RegistrationState.StateRequested && (
        <>
          <p className="text-sm">
            {t("orgBots.requested", { organization: org.name, name: r.name })}
          </p>
          <Button
            variant="outline"
            size="sm"
            className="self-start"
            disabled={working}
            onClick={end}
          >
            {t("orgBots.cancelRequest")}
          </Button>
        </>
      )}
      {r.state === RegistrationState.StateActive && (
        <>
          <dl
            className={
              embedded
                ? "flex flex-wrap gap-x-6 gap-y-1 text-sm"
                : "grid grid-cols-[8rem_1fr] gap-y-2 text-sm"
            }
          >
            <div className={embedded ? "flex gap-2" : "contents"}>
              <dt className="text-muted-foreground">
                {t("orgBots.isolation")}
              </dt>
              <dd>
                {r.isolation === "isolated"
                  ? t("orgBots.isolated")
                  : t("orgBots.onThisPc")}
              </dd>
            </div>
            <div className={embedded ? "flex gap-2" : "contents"}>
              <dt className="text-muted-foreground">{t("orgBots.key")}</dt>
              <dd>
                {r.credentialed
                  ? t("orgBots.keyHeld")
                  : t("orgBots.keyWaiting")}
              </dd>
            </div>
          </dl>
          <div className="flex gap-2">
            <Button
              variant="outline"
              size="sm"
              className={embedded ? "self-start" : undefined}
              onClick={() => setAsking(true)}
            >
              {t("orgBots.end")}
            </Button>
          </div>
        </>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {asking && (
        <AlertDialog
          open
          onOpenChange={(open) => !open && !working && setAsking(false)}
        >
          <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
            <AlertDialogTitle className="text-xl font-bold">
              {t("orgBots.endAsk", { name: r.name })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("orgBots.endBody", { name: r.name, organization: org.name })}
            </AlertDialogDescription>
            <div className="flex justify-end gap-2">
              <AlertDialogCancel disabled={working}>
                {t("orgBots.cancel")}
              </AlertDialogCancel>
              <Button disabled={working} onClick={end}>
                {t("orgBots.endConfirm")}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </section>
  );
}

// The bots of this PC the owner may offer: not the ones a registration
// made.
const ownBots = (
  bots: { name: string }[] | null | undefined,
  taken: string[] = [],
) => (bots ?? []).map((b) => b.name).filter((name) => !taken.includes(name));

function BotSelect({
  value,
  names,
  change,
}: {
  value: string;
  names: string[];
  change: (name: string) => void;
}) {
  return (
    <select
      value={value}
      onChange={(event) => change(event.target.value)}
      className="h-9 rounded-md border bg-background px-2 text-sm"
    >
      {names.map((name) => (
        <option key={name} value={name}>
          {name}
        </option>
      ))}
    </select>
  );
}

// Offers one of the owner's bots to the organization, under a name the
// organization will list it by.
function OfferForm({
  core,
  org,
  taken,
  close,
  sent,
}: {
  core: Core;
  org: { id: string; name: string };
  // Bots that registrations made: not the owner's to offer.
  taken: string[];
  close: () => void;
  sent: (registration: Registration) => void;
}) {
  const t = useT();
  const listing = useRead(core.listBots);
  const mine = ownBots(listing.data?.bots, taken);
  const [bot, setBot] = useState("");
  const [name, setName] = useState<string>();
  const [kind, setKind] = useState("");
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const chosen = bot || mine[0] || "";
  const called = name ?? chosen;
  const send = async (event: FormEvent) => {
    event.preventDefault();
    if (!chosen || !called.trim()) return;
    setWorking(true);
    setFailure(undefined);
    try {
      const soul = (await core.readBot(chosen)).settings.definition.soul;
      sent(await core.offerBot(org.id, called.trim(), soul, kind));
    } catch (error) {
      setFailure(t("offer.failed", { reason: message(error, t) }));
      setWorking(false);
    }
  };
  return (
    <form onSubmit={send} className="flex max-w-xl flex-col gap-4">
      <h1 className="text-xl font-bold">
        {t("offer.title", { organization: org.name })}
      </h1>
      {listing.data && mine.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t("offer.noBot")}</p>
      ) : (
        <>
          <label className="flex flex-col gap-1 text-sm">
            {t("offer.bot")}
            <BotSelect
              value={chosen}
              names={mine}
              change={(next) => {
                setBot(next);
                setName(undefined);
              }}
            />
          </label>
          <label className="flex flex-col gap-1 text-sm">
            {t("offer.name")}
            <Input
              value={called}
              onChange={(event) => setName(event.target.value)}
            />
          </label>
          <WorkspaceKindChoice core={core} value={kind} change={setKind} />
        </>
      )}
      <div className="flex gap-2">
        <Button
          type="submit"
          size="sm"
          disabled={working || !chosen || !called.trim()}
        >
          {t("offer.send")}
        </Button>
        <Button type="button" variant="outline" size="sm" onClick={close}>
          {t("orgBots.cancel")}
        </Button>
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </form>
  );
}
