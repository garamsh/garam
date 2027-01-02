import { BOT_STATUS } from "@garam/design/lib/bot-status";
import { useHeld } from "@garam/design/hooks/use-held";
import { Button } from "@garam/design/ui/button";
import { useCallback, useEffect, useRef, useState } from "react";

import { EmptyPane } from "@garam/design/components/empty-pane";
import { declaredAI, useAIWords } from "./botAI";
import { BotProfile, ClusterProfile, RegistrationProfile } from "./BotProfile";
import { RegistrationCard, stateWord } from "./BotRegistration";
import { type BotRow, BotTable } from "./BotTable";
import { SeatApply } from "./SeatApply";
import { BotUsage } from "./BotUsage";
import { availabilityState, type PlacedState, TONE_DOT } from "./placedState";
import { Dot } from "./Dot";
import { useFormat, useT } from "../i18n";
import { RowsLoading } from "../components/Loading";
import { BringSeat, runsElsewhere } from "../teams/SeatBring";
import type { Bot, Core } from "../core/place";
import { RegistrationState, type SeatView } from "../core/registeredBots";
import { botStateWord, clock, stateOf } from "./state";
import type { Undoable } from "../components/Toast";
import { usePolled } from "../lib/usePolled";
import { useRead } from "../lib/useRead";
import { useNames } from "../lib/names";
import { useSeatList } from "../teams/Teams";

type OrgBotsProps = {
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
  // Opens the chat with a bot, by the id it is chatted with by.
  chat: (bot: string) => void;
  // A bot to show, by its GRN: a new object each time.
  opened?: { id: string };
  // The bot asked for is shown, and is not to be shown again when the
  // list is next opened.
  onOpened?: () => void;
};

// An organization's Bots (ADR-0365): the bots of this PC that have a
// seat or a registration in the organization (ADR-0508, ADR-0251,
// ADR-0258), the requests that wait for an administrator, and the bots
// the organization placed on its clusters that the person may chat with
// (ADR-0303), in one list that says where each runs. A bot opens in its
// profile, where a bot of this PC is registered; its chat is in Chat.
// The owner applies for a seat with one of their bots (ADR-0394), which
// is also the menu row's action.
export function OrgBots(props: OrgBotsProps) {
  // Another organization is another list: nothing chosen or picked in
  // one carries to the next.
  return <Bots key={props.org.id} {...props} />;
}

function Bots({
  core,
  org,
  offering,
  setOffering,
  bots,
  botsChanged,
  paused,
  chat,
  opened,
  onOpened,
}: OrgBotsProps) {
  const t = useT();
  const format = useFormat();
  const words = useAIWords(core);
  const names = useNames(core);
  // The bot a row asked to delete, until its profile has heard it.
  const [removing, setRemoving] = useState<string>();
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
  const readSeats = useCallback(() => core.seats(), [core]);
  const seats = usePolled(readSeats);
  const elsewhere = (seats.data ?? []).filter(
    (s) => s.organization === org.id && runsElsewhere(s),
  );
  const slugOf = (seat: SeatView) => seat.slug || `reg-${seat.id}`;
  const seatList = useSeatList();
  const [chosen, setChosen] = useHeld<string | undefined>(
    { org: org.id, screen: "bots", id: "open" },
    undefined,
  );
  // The bot asked for by another screen, chosen once it is read.
  const answered = useRef<{ id: string }>(undefined);
  // The bot whose profile applies for a seat with it.
  const [applying, setApplying] = useState<string>();
  // An application went out, which the list says until another is begun.
  const [sent, setSent] = useState(false);
  const apply = (bot: string) => {
    setSent(false);
    setApplying(bot);
  };
  const applied = (done: boolean) => {
    setApplying(undefined);
    setOffering(false);
    if (!done) return;
    setSent(true);
    seatList.reread?.();
  };
  const here = (data ?? []).filter(
    (r) =>
      r.organization === org.id && r.state !== RegistrationState.StateEnded,
  );
  // A registration is a bot's once the organization accepted it. One
  // with no bot of this PC is a request that waits, or one whose bot
  // left the PC.
  const registrationOf = (bot: string) => here.find((r) => r.bot === bot);
  const withoutBot = here.filter(
    (r) => !bots?.some((bot) => bot.name === r.bot),
  );
  // The bots registrations made: not the owner's to offer.
  const taken = (data ?? []).map((r) => r.bot).filter(Boolean);
  // The bots of this PC that are this organization's.
  const ours = (bots ?? []).filter(
    (bot) =>
      registrationOf(bot.name) ||
      seats.data?.some((s) => s.organization === org.id && s.bot === bot.name),
  );
  // Those this PC lists neither a bot nor a registration of.
  const away = elsewhere.filter(
    (s) =>
      !bots?.some((bot) => bot.name === s.bot) &&
      !withoutBot.some((r) => r.slug === slugOf(s)),
  );
  const moveHere = (seat: SeatView | undefined) =>
    seat && (
      <BringSeat
        core={core}
        seat={seat}
        kept={!!bots?.some((bot) => bot.name === seat.bot)}
        moved={() => {
          seats.refresh();
          done();
        }}
      />
    );
  // How many of the organization's skills wait to be accepted for the
  // bot in its seat (ADR-0429); the Inbox is where they are read.
  const waitingSkills = (bot: string) => {
    const count = (seats.data ?? []).find(
      (s) => s.organization === org.id && s.bot === bot,
    )?.skillsWaiting;
    return count ? (
      <p className="text-sm">{t("skills.inbox", { count: String(count) })}</p>
    ) : null;
  };
  const done = () => {
    refresh();
    botsChanged();
  };
  const rows: BotRow[] = [
    ...ours.map((bot): BotRow => {
      const { kind } = stateOf(bot, t, (at) => clock(at, format.time));
      return {
        id: bot.name,
        name: names(bot.name),
        avatar: bot.name,
        word: botStateWord(kind, t),
        dot: <Dot kind={kind} />,
        ai: words(declaredAI(bot), "column"),
        bot,
      };
    }),
    ...withoutBot.map((r): BotRow => ({
      id: r.id,
      name: r.name,
      avatar: r.slug,
      word: t(stateWord(r.state)),
      dot: <Dot kind="notReady" />,
      ai: words(r.ai, "column"),
    })),
    ...away.map((s): BotRow => ({
      id: `seat:${s.id}`,
      name: (s.accepted ?? s.terms).name,
      avatar: slugOf(s),
      word: t("seat.away"),
      dot: <Dot kind="notReady" />,
      ai: "",
    })),
    ...(placed.data ?? []).map(({ bot, state }): BotRow => ({
      id: bot.grn,
      name: bot.name,
      avatar: bot.grn,
      word: t(`orgBots.state.${state}`),
      dot: (
        <span
          aria-hidden
          className={`size-2.5 shrink-0 rounded-full ${state === "notChecked" ? TONE_DOT.neutral : TONE_DOT[BOT_STATUS[state].tone]}`}
        />
      ),
      ai: words(bot.ai, "column"),
      where: bot.instanceName,
    })),
  ];
  useEffect(() => {
    if (!opened || answered.current === opened) return;
    const slug = opened.id.split("/").pop();
    const registration = data?.find(
      (r) => r.organization === org.id && r.slug === slug,
    );
    const id = placed.data?.some(({ bot }) => bot.grn === opened.id)
      ? opened.id
      : registration &&
        (bots?.some((bot) => bot.name === registration.bot)
          ? registration.bot
          : registration.id);
    if (!id) return;
    answered.current = opened;
    setChosen(id);
    onOpened?.();
  }, [opened, onOpened, data, placed.data, bots, org.id]);
  const close = () => setChosen(undefined);
  const profile = () => {
    const bot = bots?.find((one) => one.name === chosen);
    if (bot) {
      const registration = registrationOf(bot.name);
      return (
        <BotProfile
          key={bot.name}
          core={core}
          name={bot.name}
          bot={bot}
          now={Date.now()}
          changed={botsChanged}
          paused={paused}
          close={close}
          chat={() => chat(bot.name)}
          removing={removing === bot.name}
          asked={() => setRemoving(undefined)}
        >
          {moveHere(elsewhere.find((s) => s.bot === bot.name))}
          {waitingSkills(bot.name)}
          <h3 className="text-sm font-semibold">{org.name}</h3>
          {registration ? (
            <RegistrationCard
              core={core}
              org={org}
              registration={registration}
              here
              changed={done}
            />
          ) : taken.includes(bot.name) ? null : (
            <Button
              size="sm"
              variant="outline"
              className="self-start"
              onClick={() => apply(bot.name)}
            >
              {t("botProfile.apply", { organization: org.name })}
            </Button>
          )}
        </BotProfile>
      );
    }
    const request = withoutBot.find((r) => r.id === chosen);
    if (request) {
      return (
        <RegistrationProfile
          key={request.id}
          name={request.name}
          avatar={request.slug}
          state={t(stateWord(request.state))}
          ai={words(request.ai)}
          close={close}
        >
          {request.bot && (
            <p className="text-sm text-muted-foreground">
              {t("botScreen.gone")}
            </p>
          )}
          {moveHere(elsewhere.find((s) => slugOf(s) === request.slug))}
          <RegistrationCard
            core={core}
            org={org}
            registration={request}
            here={false}
            changed={done}
          />
        </RegistrationProfile>
      );
    }
    const seat = away.find((s) => `seat:${s.id}` === chosen);
    if (seat) {
      return (
        <RegistrationProfile
          key={seat.id}
          name={(seat.accepted ?? seat.terms).name}
          avatar={slugOf(seat)}
          state={t("seat.away")}
          ai=""
          close={close}
        >
          {moveHere(seat)}
        </RegistrationProfile>
      );
    }
    const cluster = placed.data?.find((one) => one.bot.grn === chosen)?.bot;
    if (cluster) {
      return (
        <ClusterProfile
          key={cluster.grn}
          core={core}
          bot={cluster}
          close={close}
          chat={() => chat(cluster.grn)}
        />
      );
    }
    return null;
  };
  const above = (
    <>
      {seatList.list}
      {!!seats.failure && (
        <p role="alert" className="text-xs text-danger">
          {t("seat.away.unread")}
        </p>
      )}
      <BotUsage core={core} org={org.id} />
      {/* One line, for the first read that failed; what the other
          read is listed. */}
      {failure ? (
        <p role="alert" className="text-xs text-danger">
          {t("orgBots.readFailed", { reason: failure })}
        </p>
      ) : (
        placed.failure && (
          <p role="alert" className="text-xs text-danger">
            {t("orgBots.clusterFailed", { reason: placed.failure })}
          </p>
        )
      )}
      {sent && (
        <p role="status" className="text-sm">
          {t("apply.sent", { organization: org.name })}
        </p>
      )}
      {(offering || applying) && (
        <SeatApply
          core={core}
          org={org}
          taken={taken}
          bot={applying}
          close={applied}
        />
      )}
    </>
  );
  // Until both reads answer, the list is not yet known.
  const reading =
    (!data && !failure) ||
    (!placed.data && !placed.failure) ||
    (!seats.data && !seats.failure);
  if (reading || !rows.length) {
    return (
      <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-8 py-7">
        {above}
        {reading ? (
          <RowsLoading />
        ) : (
          !failure && !placed.failure && <EmptyPane line={t("orgBots.none")} />
        )}
      </div>
    );
  }
  return (
    <BotTable
      title={t("orgBots.list", { name: org.name })}
      rows={rows}
      chosen={chosen}
      held={{ org: org.id, screen: "bots" }}
      choose={(id) => {
        setOffering(false);
        setChosen(id);
      }}
      core={core}
      changed={botsChanged}
      above={above}
      more={seatList.more}
      remove={(bot) => {
        setRemoving(bot.name);
        setOffering(false);
        setChosen(bot.name);
      }}
    >
      {profile()}
    </BotTable>
  );
}
