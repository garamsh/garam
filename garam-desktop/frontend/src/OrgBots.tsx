import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { type FormEvent, useCallback, useState } from "react";

import { BotScreen } from "./BotScreen";
import { BotUsage } from "./BotUsage";
import { HubAvatar } from "./HubAvatar";
import { WorkspaceKindChoice } from "./WorkspaceKindChoice";
import { useT } from "./i18n";
import { InColumn } from "./ListColumn";
import { message } from "./message";
import type { Bot, Core } from "./place";
import {
  type BotRequest,
  type Hosting,
  HostingState,
  type Registration,
  RegistrationState,
} from "./registeredBots";
import type { Undoable } from "./Toast";
import { useRead } from "./useRead";
import { usePolled } from "./usePolled";

// The bots an organization has with this PC: the registered bots it
// lists, the bots this PC hosts for it (ADR-0315), and the offers,
// invitations and requests that wait for an answer (ADR-0251,
// ADR-0258). Offering a bot is the header's action. An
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
  // Reading the invitations stores the invited ones, so the next read of
  // the registrations lists them.
  const invited = useRead(core.invitations);
  // The bots this organization asked the person to create.
  const requested = useRead(core.botRequests);
  const asked = (requested.data ?? []).filter((q) => q.organization === org.id);
  // The bots this PC hosts for this organization, not those given back.
  const hostedRead = useRead(core.hostedBots);
  const hosted = (hostedRead.data ?? []).filter(
    (h) => h.organization === org.id && h.state !== HostingState.StateReturned,
  );
  const [notice, setNotice] = useState<string>();
  const [selected, setSelected] = useState<string>();
  const here = (data ?? []).filter(
    (r) =>
      r.organization === org.id && r.state !== RegistrationState.StateEnded,
  );
  const active = here.filter((r) => r.state === RegistrationState.StateActive);
  const waiting = here.filter((r) => r.state !== RegistrationState.StateActive);
  const chosenRequest = offering
    ? undefined
    : asked.find((q) => q.id === selected);
  const chosenHosting =
    offering || chosenRequest
      ? undefined
      : hosted.find((h) => h.id === selected);
  const chosen =
    offering || chosenRequest || chosenHosting
      ? undefined
      : (here.find((r) => r.id === selected) ?? here[0]);
  // The bots registrations made: not the owner's to offer or to answer
  // with.
  const taken = (data ?? []).map((r) => r.bot).filter(Boolean);
  const choose = (id: string) => {
    setNotice(undefined);
    setOffering(false);
    setSelected(id);
  };
  const done = () => {
    refresh();
    invited.refresh();
    requested.refresh();
    hostedRead.refresh();
    botsChanged();
  };
  // An active registration of a bot this PC holds is shown with the
  // bot's screen under it.
  const embedded =
    !offering &&
    !chosenRequest &&
    chosen?.state === RegistrationState.StateActive
      ? chosen.bot
      : chosenHosting?.state === HostingState.StateHosting
        ? chosenHosting.bot
        : "";
  const top = (
    <>
      <BotUsage core={core} org={org.id} />
      {(failure || invited.failure) && (
        <p role="alert" className="text-xs text-danger">
          {t("orgBots.readFailed", {
            reason: failure ?? invited.failure ?? "",
          })}
        </p>
      )}
      {notice && (
        <p role="status" className="text-sm">
          {notice}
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
            rows={[...active.map(row), ...hosted.map(hostedRow)]}
            chosen={chosenHosting?.id ?? chosen?.id}
            choose={choose}
          />
          <Group
            title={t("orgBots.waiting")}
            rows={[
              ...asked.map((q) => ({
                id: q.id,
                name: q.name,
                avatar: q.name,
                word: "orgBots.state.asked" as const,
              })),
              ...waiting.map(row),
            ]}
            chosen={chosenRequest?.id ?? chosen?.id}
            choose={choose}
          />
          {here.length + asked.length + hosted.length === 0 && (
            <p className="px-2 text-sm text-muted-foreground">
              {t("orgBots.none")}
            </p>
          )}
        </nav>
      </InColumn>
      {(chosen || chosenHosting) && embedded ? (
        <div className="flex min-w-0 flex-1 flex-col">
          <div className="flex shrink-0 flex-col gap-3 border-b px-6 py-3">
            {top}
            {chosenHosting ? (
              <HostedCard
                key={chosenHosting.id}
                core={core}
                org={org}
                hosting={chosenHosting}
                changed={done}
                embedded
              />
            ) : (
              chosen && (
                <Card
                  key={chosen.id}
                  core={core}
                  org={org}
                  registration={chosen}
                  taken={taken}
                  changed={done}
                  embedded
                />
              )
            )}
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
          ) : chosenRequest ? (
            <RequestCard
              key={chosenRequest.id}
              core={core}
              org={org}
              request={chosenRequest}
              decided={(answer) => {
                setNotice(answer);
                done();
              }}
            />
          ) : chosenHosting ? (
            <HostedCard
              key={chosenHosting.id}
              core={core}
              org={org}
              hosting={chosenHosting}
              changed={done}
            />
          ) : chosen ? (
            <Card
              key={chosen.id}
              core={core}
              org={org}
              registration={chosen}
              taken={taken}
              changed={done}
            />
          ) : (
            <p className="text-sm text-muted-foreground">{t("orgBots.none")}</p>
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
  word:
    | ReturnType<typeof stateWord>
    | "orgBots.state.asked"
    | ReturnType<typeof hostedWord>;
};

const hostedRow = (h: Hosting): Row => ({
  id: h.id,
  name: h.name,
  avatar: h.bot || h.name,
  word: hostedWord(h.state),
});

const hostedWord = (state: HostingState) =>
  state === HostingState.StateStopped
    ? "orgBots.state.stopped"
    : "orgBots.state.hosting";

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
              className={`flex w-full items-center gap-3 rounded-lg px-2 py-2 text-left hover:bg-muted/50 ${r.id === chosen ? "bg-muted" : ""}`}
            >
              <HubAvatar id={r.avatar} size={28} />
              <span className="min-w-0 flex-1 truncate text-sm font-semibold">
                {r.name}
              </span>
              <span className="text-xs text-muted-foreground">{t(r.word)}</span>
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}

const stateWord = (state: RegistrationState) =>
  state === RegistrationState.StateRequested
    ? "orgBots.state.requested"
    : state === RegistrationState.StateInvited
      ? "orgBots.state.invited"
      : state === RegistrationState.StateActive
        ? "orgBots.state.active"
        : "orgBots.state.ended";

// A bot the organization asked the person to create: its name and SOUL,
// which never change, and the answer.
function RequestCard({
  core,
  org,
  request: q,
  decided,
}: {
  core: Core;
  org: { id: string; name: string };
  request: BotRequest;
  // The request was answered; notice is what the page says of it.
  decided: (notice?: string) => void;
}) {
  const t = useT();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  // An acceptance is the organization's approval of this PC as the bot's
  // host (ADR-0315), so the PC hosts it at once. A hosting that fails is
  // finished by the app while it runs.
  const host = () =>
    core.hostBotRequest(q.id).then(
      () => t("orgBots.accepted", { name: q.name, organization: org.name }),
      (error: unknown) =>
        t("orgBots.hostFailed", { name: q.name, reason: message(error, t) }),
    );
  const answer = (accept: boolean) => {
    setWorking(true);
    setFailure(undefined);
    (accept
      ? core.acceptBotRequest(q.id).then(host)
      : core.refuseBotRequest(q.id).then(() => undefined)
    ).then(
      (notice) => {
        setWorking(false);
        decided(notice);
      },
      (error: unknown) => {
        setFailure(
          t(accept ? "orgBots.acceptFailed" : "orgBots.refuseFailed", {
            reason: message(error, t),
          }),
        );
        setWorking(false);
      },
    );
  };
  return (
    <section className="flex max-w-xl flex-col gap-4">
      <div className="flex items-center gap-3">
        <HubAvatar id={q.name} size={40} />
        <h1 className="min-w-0 truncate text-xl font-bold">{q.name}</h1>
      </div>
      <p className="text-sm">
        {t("orgBots.asked", {
          requester: q.requestedBy,
          organization: org.name,
          name: q.name,
        })}
      </p>
      <div className="flex flex-col gap-1">
        <h2 className="text-xs font-semibold text-muted-foreground">
          {t("orgBots.soul")}
        </h2>
        <p className="whitespace-pre-wrap rounded-md border p-3 text-sm">
          {q.soul}
        </p>
      </div>
      <div className="flex gap-2">
        <Button size="sm" disabled={working} onClick={() => answer(true)}>
          {t("orgBots.accept")}
        </Button>
        <Button
          variant="outline"
          size="sm"
          disabled={working}
          onClick={() => answer(false)}
        >
          {t("orgBots.refuse")}
        </Button>
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </section>
  );
}

// One registration: where it stands, and what its owner can do with it.
function Card({
  core,
  org,
  registration: r,
  taken,
  changed,
  embedded = false,
}: {
  core: Core;
  org: { id: string; name: string };
  registration: Registration;
  taken: string[];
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
      {r.state === RegistrationState.StateInvited && (
        <Answer
          core={core}
          registration={r}
          org={org}
          taken={taken}
          changed={changed}
          decline={end}
          working={working}
        />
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

// An invitation is answered with one of the owner's bots: its name and
// SOUL cross, and nothing else.
function Answer({
  core,
  registration: r,
  org,
  taken,
  changed,
  decline,
  working: declining,
}: {
  core: Core;
  registration: Registration;
  org: { id: string; name: string };
  taken: string[];
  changed: () => void;
  decline: () => void;
  working: boolean;
}) {
  const t = useT();
  const [bot, setBot] = useState("");
  const [kind, setKind] = useState("");
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const listing = useRead(core.listBots);
  const mine = ownBots(listing.data?.bots, taken);
  const chosen = bot || mine[0] || "";
  const send = async (event: FormEvent) => {
    event.preventDefault();
    if (!chosen) return;
    setWorking(true);
    setFailure(undefined);
    try {
      const soul = (await core.readBot(chosen)).settings.definition.soul;
      await core.answerInvitation(r.id, r.name, soul, kind);
      changed();
    } catch (error) {
      setFailure(t("orgBots.answerFailed", { reason: message(error, t) }));
    } finally {
      setWorking(false);
    }
  };
  return (
    <form onSubmit={send} className="flex flex-col gap-3">
      <p className="text-sm">
        {t("orgBots.invited", { organization: org.name, name: r.name })}
      </p>
      {listing.data && mine.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t("offer.noBot")}</p>
      ) : (
        <label className="flex flex-col gap-1 text-sm">
          {t("orgBots.answer")}
          <BotSelect value={chosen} names={mine} change={setBot} />
        </label>
      )}
      <WorkspaceKindChoice core={core} value={kind} change={setKind} />
      <div className="flex gap-2">
        <Button type="submit" size="sm" disabled={working || !chosen}>
          {t("orgBots.answerSend")}
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={working || declining}
          onClick={decline}
        >
          {t("orgBots.decline")}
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

// A bot this PC hosts for the organization: where it runs, and what the
// person can do with it here. A stop keeps the bot, its supervisor and
// its key; giving it back ends this PC's hosting, and the organization
// keeps the bot with no host.
function HostedCard({
  core,
  org,
  hosting: h,
  changed,
  embedded = false,
}: {
  core: Core;
  org: { id: string; name: string };
  hosting: Hosting;
  changed: () => void;
  // The bot's own screen is under it, with the bot's name and state.
  embedded?: boolean;
}) {
  const t = useT();
  const [asking, setAsking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [working, setWorking] = useState(false);
  const act = (step: (id: string) => Promise<unknown>) => {
    setWorking(true);
    setFailure(undefined);
    step(h.id).then(
      () => {
        setWorking(false);
        setAsking(false);
        changed();
      },
      (error: unknown) => {
        setFailure(t("orgBots.hostedFailed", { reason: message(error, t) }));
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
          <HubAvatar id={h.bot || h.name} size={40} />
          <div className="min-w-0">
            <h1 className="truncate text-xl font-bold">{h.name}</h1>
            <p className="text-sm text-muted-foreground">
              {t(hostedWord(h.state))}
            </p>
          </div>
        </div>
      )}
      {!embedded && (
        <p className="text-sm">
          {t("orgBots.hosted", { organization: org.name, name: h.name })}
        </p>
      )}
      <dl
        className={
          embedded
            ? "flex flex-wrap gap-x-6 gap-y-1 text-sm"
            : "grid grid-cols-[8rem_1fr] gap-y-2 text-sm"
        }
      >
        <div className={embedded ? "flex gap-2" : "contents"}>
          <dt className="text-muted-foreground">{t("orgBots.isolation")}</dt>
          <dd>
            {h.isolation === "isolated"
              ? t("orgBots.isolated")
              : t("orgBots.onThisPc")}
          </dd>
        </div>
        <div className={embedded ? "flex gap-2" : "contents"}>
          <dt className="text-muted-foreground">{t("orgBots.key")}</dt>
          <dd>
            {h.credentialed ? t("orgBots.keyHeld") : t("orgBots.keyWaiting")}
          </dd>
        </div>
      </dl>
      <div className="flex gap-2">
        {h.state === HostingState.StateHosting ? (
          <Button
            variant="outline"
            size="sm"
            disabled={working || !h.bot}
            onClick={() => act(core.stopHosted)}
          >
            {t("orgBots.stop")}
          </Button>
        ) : (
          <Button
            size="sm"
            disabled={working}
            onClick={() => act(core.startHosted)}
          >
            {t("orgBots.start")}
          </Button>
        )}
        <Button
          variant="outline"
          size="sm"
          disabled={working}
          onClick={() => setAsking(true)}
        >
          {t("orgBots.giveBack")}
        </Button>
      </div>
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
              {t("orgBots.giveBackAsk", {
                name: h.name,
                organization: org.name,
              })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("orgBots.giveBackBody", {
                name: h.name,
                organization: org.name,
              })}
            </AlertDialogDescription>
            <div className="flex justify-end gap-2">
              <AlertDialogCancel disabled={working}>
                {t("orgBots.cancel")}
              </AlertDialogCancel>
              <Button disabled={working} onClick={() => act(core.returnHosted)}>
                {t("orgBots.giveBackConfirm")}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </section>
  );
}
