import { useCallback, useMemo } from "react";

import type { CoworkCore } from "../core/coworkCore";
import type { OrgMailPage } from "../core/orgMail";
import {
  filled,
  filledTasks,
  latestDone,
  latestMail,
  latestMove,
  latestNotice,
  type OrgPart,
  useKept,
  useOrgsAlone,
} from "../orgs/orgAlone";
import { joinReads, unreadOrg } from "../core/orgReads";
import { type HubCore, Kind, OWNER } from "../core/hub";
import { waitsInInbox } from "../chat/cardsPort";
import { ORG_REFRESH_MS } from "../core/orgChats";
import { useOrgPresence } from "../orgs/orgPresence";
import type { Core } from "../core/place";
import { useT } from "../i18n";
import { type SeatCore, seatWaits } from "./InboxSeat";
import { readApplications } from "./applications";
import { seatsPort, useSeatsEnv } from "../teams/seatsPort";
import { seatSkillsPort, useSkillsEnv } from "../skills/skillsPort";
import { useInboxTasks } from "./InboxTasks";
import { message } from "../lib/message";
import { nameOf } from "../lib/names";
import { useTags, type OrganizationNames } from "./organizationTags";
import { type Registration, type SeatView } from "../core/registeredBots";
import { answeredInTime, type InboxNotices } from "../core/tasks";
import { waits } from "./SiteAddress";
import { useOwnLock } from "../cowork/useOwnLock";
import { usePolled } from "../lib/usePolled";
import { type Notice, threadsOf } from "./inboxNotices";
import { useOrgMail } from "./useOrgMail";
import { useWaitingReads } from "./useWaitingReads";

// Without a read of the registrations no bot is an organization's.
const noRegistrations = async (): Promise<Registration[]> => [];
const noSeats = async (): Promise<SeatView[]> => [];
const noApplications = async (): ReturnType<typeof readApplications> => ({
  list: [],
});

// Without a read of the organizations' mail there is none.
const noOrgMail = async (): Promise<OrgMailPage> => ({ mail: [] });

// Where no presence is read, no face says how its party stands.
const noPresence: Pick<Core, "presence"> = { presence: async () => [] };

// Without tasks there are no notices of a page.
const noNotices = async (): Promise<InboxNotices | undefined> => undefined;

// What the Inbox shows: everything it reads for the box it is on, with
// the organizations' parts that were read alone, and what is listed of
// it.
export function useInboxReads({
  core,
  box,
  organizations,
  keeper,
  account,
  cowork,
  seats,
  orgMail = noOrgMail,
  olderOrgMail = noOrgMail,
  orgMailOf,
  registrations = noRegistrations,
}: {
  core: HubCore & Partial<Pick<Core, "presence">>;
  box: string;
  organizations: OrganizationNames;
  keeper?: Core;
  account?: string;
  cowork?: CoworkCore;
  seats?: SeatCore;
  orgMail?: () => Promise<OrgMailPage>;
  olderOrgMail?: (pageToken: string) => Promise<OrgMailPage>;
  orgMailOf?: (org: string) => Promise<OrgMailPage>;
  registrations?: () => Promise<Registration[]>;
}) {
  const t = useT();
  const mine = box === OWNER;
  const participants = usePolled(core.participants).data;
  const names = nameOf(participants);
  const bots = useMemo(
    () => participants?.filter((one) => one.kind === Kind.KindBot) ?? [],
    [participants],
  );
  const isBot = (id: string) => bots.some((one) => one.id === id);
  const read = useCallback(() => core.exchanged(box), [core, box]);
  const { data: mails, failure, refresh } = usePolled(read);
  const {
    held,
    heldTasks,
    heldComments,
    addresses,
    grants,
    asks,
    cards,
    orgCards,
    cardPort,
  } = useWaitingReads(core);
  const chats = usePolled(useCallback(() => core.conversations(OWNER), [core]));
  const connectors = usePolled(core.connectors).data;
  const orgMailRead = usePolled(orgMail);
  const seatsRead = usePolled(seats ? seats.seats : noSeats);
  const keptOrgs = [...organizations.keys()].join(" ");
  const applications = usePolled(
    useCallback(
      () =>
        keeper
          ? readApplications(
              keeper,
              account ?? "",
              keptOrgs ? keptOrgs.split(" ") : [],
            )
          : noApplications(),
      [keeper, keptOrgs, account],
    ),
  );
  const seatsEnv = useSeatsEnv();
  const seatPort = useMemo(
    () => keeper && seatsPort(keeper, account),
    [keeper, account],
  );
  const calls = cowork?.tasks;
  const skillsEnv = useSkillsEnv();
  const seatSkills = useMemo(
    () =>
      cowork?.skills && account
        ? seatSkillsPort(cowork.skills, account)
        : undefined,
    [cowork, account],
  );
  const alone = useOrgsAlone(
    useCallback(
      async (org: string): Promise<OrgPart> => {
        // A part that fails leaves its list's line standing.
        const [lists, mail] = await Promise.all([
          calls && answeredInTime(calls.ofOrg(org)).catch(() => undefined),
          orgMailOf && answeredInTime(orgMailOf(org)).catch(() => undefined),
        ]);
        return { ...lists, mail };
      },
      [calls, orgMailOf],
    ),
  );
  const orgMails = {
    ...orgMailRead,
    data: filled(
      orgMailRead.data,
      alone.parts.map((one) => one.mail),
      "mail",
      latestMail,
    ),
  };
  const { heldMails, nextToken, olderReads, olderFailure, showOlder, reread } =
    useOrgMail(orgMails.data, olderOrgMail);
  const tags = useTags(core.mailOrganizations);
  const registered = usePolled(registrations).data;
  // The bots that are not an organization's, which a seat's bot may be
  // shown as one with.
  const ownBots = bots.filter(
    (one) => !registered?.some((of) => of.bot === one.id),
  );
  const connectorName = (id: string) =>
    connectors?.find((one) => one.id === id)?.name ?? id;
  const tasksRead = useInboxTasks(
    calls,
    cowork,
    alone.parts.flatMap((one) => one.tasks?.tasks ?? []),
  );
  const tasks = {
    ...tasksRead,
    open: {
      ...tasksRead.open,
      data: filledTasks(
        tasksRead.open.data,
        alone.parts.map((one) => one.tasks),
        latestMove,
      ),
    },
    done: {
      ...tasksRead.done,
      data: filledTasks(
        tasksRead.done.data,
        alone.parts.map((one) => one.done),
        latestDone,
      ),
    },
  };
  const lock = useOwnLock(cowork);
  const noticesRaw = usePolled(
    useCallback(() => (calls ? calls.notices() : noNotices()), [calls]),
  );
  const pageNotices = {
    ...noticesRaw,
    data: filled(
      noticesRaw.data,
      alone.parts.map((one) => one.notices),
      "notices",
      latestNotice,
    ),
  };
  useKept(
    alone.keep,
    joinReads(
      tasksRead.open.data?.orgs,
      tasksRead.done.data?.orgs,
      noticesRaw.data?.orgs,
      orgMailRead.data?.orgs,
    ),
  );
  const threads = useMemo(() => threadsOf(mails ?? [], box), [mails, box]);
  const notices: Notice[] = mine
    ? [
        ...(asks.data ?? []).map((one) => ({ ask: one })),
        ...[...(cards.data ?? []), ...(orgCards.data ?? [])]
          .filter(waitsInInbox)
          .map((one) => ({ card: one })),
        ...(grants.data ?? []).map((one) => ({ grant: one })),
        ...(held.data ?? []).map((one) => ({ held: one })),
        ...(heldTasks.data ?? []).map((one) => ({ heldTask: one })),
        ...(heldComments.data ?? []).map((one) => ({ heldComment: one })),
        ...(addresses.data ?? [])
          .filter(waits)
          .map((one) => ({ address: one })),
        ...(seatsRead.data ?? [])
          .filter(seatWaits)
          .map((one) => ({ seat: one })),
        ...(seatSkills
          ? (seatsRead.data ?? [])
              .filter((one) => one.skillsWaiting > 0)
              .map((one) => ({ skills: one }))
          : []),
        ...(applications.data?.list ?? []).map((one) => ({
          application: one,
        })),
        // A bot's answer in Chat: the chat's last word is the bot's.
        ...(chats.data ?? [])
          .filter((one) => isBot(one.with) && one.last.sender === one.with)
          .map((one) => ({ answer: one })),
        ...(pageNotices.data?.notices ?? []).map((one) => ({ cowork: one })),
        ...heldMails.map((one) => ({ orgMail: one })),
      ]
    : [];
  const reads = joinReads(
    tasks.open.data?.orgs,
    tasks.done.data?.orgs,
    pageNotices.data?.orgs,
    orgMails.data?.orgs,
    olderReads,
  );
  const failedOrgs = reads.filter(unreadOrg);
  // Something is missing, so no count is shown as the whole of it.
  const partial =
    failedOrgs.length > 0 ||
    !!tasks.open.data?.orgsUnread ||
    !!pageNotices.data?.orgsUnread;
  // How the members and bots of each organization listed stand.
  const presence = useOrgPresence(
    core.presence ? (core as Pick<Core, "presence">) : noPresence,
    [
      ...new Set([
        ...(tasks.open.data?.tasks ?? []).map((one) => one.org),
        ...notices.map((one) => ("cowork" in one ? one.cowork.org : undefined)),
      ]),
    ]
      .filter(Boolean)
      .sort()
      .join(" "),
    ORG_REFRESH_MS,
  );
  // Only what was reported is said: one nothing is known of has no
  // status. With no organization named, any of those read may say it.
  const standingOf = (org: string | undefined, who: string) => {
    if (org) return presence.get(org)?.get(who)?.status;
    for (const read of presence.values()) {
      const said = read.get(who)?.status;
      if (said) return said;
    }
    return undefined;
  };
  const applicationsFailure =
    applications.failure ??
    (applications.data?.failure === undefined
      ? undefined
      : message(applications.data.failure, t));
  const readFailure =
    failure ??
    (mine
      ? (tasks.open.failure ??
        tasks.done.failure ??
        pageNotices.failure ??
        asks.failure ??
        cards.failure ??
        held.failure ??
        heldTasks.failure ??
        heldComments.failure ??
        addresses.failure ??
        grants.failure ??
        chats.failure ??
        orgMails.failure ??
        seatsRead.failure ??
        applicationsFailure)
      : undefined);
  const noticesRead = !!(
    asks.data &&
    cards.data &&
    grants.data &&
    held.data &&
    heldTasks.data &&
    heldComments.data &&
    addresses.data &&
    chats.data &&
    orgMails.data &&
    // Seats that cannot be read hold back nothing else.
    (seatsRead.data || seatsRead.failure) &&
    (applications.data || applications.failure) &&
    (!calls || pageNotices.data)
  );
  return {
    participants,
    names,
    bots,
    isBot,
    mails,
    failure,
    refresh,
    held,
    heldTasks,
    heldComments,
    addresses,
    grants,
    asks,
    cards,
    orgCards,
    cardPort,
    orgMails,
    seatsRead,
    applications,
    seatsEnv,
    seatPort,
    calls,
    skillsEnv,
    seatSkills,
    alone,
    heldMails,
    nextToken,
    olderFailure,
    showOlder,
    reread,
    tags,
    registered,
    ownBots,
    connectorName,
    tasks,
    lock,
    pageNotices,
    threads,
    notices,
    failedOrgs,
    partial,
    reads,
    standingOf,
    readFailure,
    noticesRead,
  };
}

export type InboxReads = ReturnType<typeof useInboxReads>;
