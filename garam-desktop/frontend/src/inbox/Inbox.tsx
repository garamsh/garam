import { InboxCardPane, InboxCardRow } from "@garam/design/inbox/card";
import { useHanded } from "@garam/design/hooks/use-handed";
import { InboxGroupHeading, InboxRule } from "@garam/design/components/inbox";
import { SeatApplication } from "@garam/design/seats/application";
import { SeatSkills } from "@garam/design/skills/accept";
import { SkillsProvider } from "@garam/design/skills/env";
import { SkillsWaitingRow } from "@garam/design/skills/waiting-row";
import { InboxTabs } from "@garam/design/inbox/heading";
import { InboxEmpty, NoticeList } from "@garam/design/inbox/notice-list";
import {
  InboxChoose,
  InboxReading,
  InboxLetter,
} from "@garam/design/inbox/reading";
import type { RowAction } from "@garam/design/inbox/row";
import { Button } from "@garam/design/ui/button";
import {
  CheckIcon,
  ChevronRightIcon,
  ChevronUpIcon,
  ExternalLinkIcon,
  MessageCircleIcon,
  PencilIcon,
} from "lucide-react";
import { useHeld } from "@garam/design/hooks/use-held";
import { NEW_MESSAGE, NEW_RECIPIENT } from "../chat/drafts";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { sentWhen } from "../lib/sentWhen";
import type { CoworkCore } from "../core/coworkCore";
import { GrantAsk, grantAsk } from "./GrantAsk";
import { HeldCommentRequest } from "./HeldComment";
import { mentionedIn } from "./mentions";
import { HeldMessage, HeldTaskRequest } from "./HeldMessage";
import type { OrgMail, OrgMailPage } from "../core/orgMail";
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
import { OrgFilter, OrgUnread } from "./OrgFilter";
import { joinReads, type OrgRead, unreadOrg } from "../core/orgReads";
import {
  type Conversation,
  type GrantRequest,
  type HubCore,
  Kind,
  type Mail,
  type OwnerAsk as Ask,
  OWNER,
  type Participant,
  type Sent,
  type SiteAddress,
  type Standing,
} from "../core/hub";
import { HubAvatar } from "../components/HubAvatar";
import { Avatar, PartyFace, Row } from "./InboxRow";
import {
  type AppCard,
  drawnCard,
  useCardPort,
  waitsInInbox,
} from "../chat/cardsPort";
import { LIST_EVERY } from "../chat/works";
import { ORG_REFRESH_MS } from "../core/orgChats";
import { useOrgPresence } from "../orgs/orgPresence";
import type { Core } from "../core/place";
import { useFormat, useT } from "../i18n";
import {
  InboxSeat,
  type SeatCore,
  seatAt,
  seatKey,
  seatWaits,
} from "./InboxSeat";
import {
  type Application,
  readApplications,
  SEATS_CHANGED,
} from "./applications";
import { seatsPort, useSeatsEnv } from "../teams/seatsPort";
import { seatSkillsPort, useSkillsEnv } from "../skills/skillsPort";
import {
  ChatRow,
  Compose,
  type Counterpart,
  DetailHead,
  folded,
  InboxThread,
} from "./InboxThread";
import {
  taskKey,
  TaskPane,
  TaskRows,
  useInboxTasks,
  useSpaceName,
} from "./InboxTasks";
import { InColumn } from "../menu/ListColumn";
import { RowsLoading } from "../components/Loading";
import { Markdown } from "../components/Markdown";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import { nameOf } from "../lib/names";
import { OwnerAsk } from "./OwnerAsk";
import {
  NO_ORGANIZATIONS,
  tagNames,
  useTags,
  type OrganizationNames,
} from "./organizationTags";
import {
  type Registration,
  RegistrationState,
  type SeatView,
} from "../core/registeredBots";
import { answeredInTime, type InboxNotices, TASK_CHANGED } from "../core/tasks";
import { addressTitle, SiteAddressNotice, waits } from "./SiteAddress";
import { useOwnLock } from "../cowork/useOwnLock";
import type {
  HeldComment,
  HeldTask,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/bottool";
import { Move } from "../../bindings/github.com/garamsh/garam/lib/cowork";
import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import type { SeatLink } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { usePolled } from "../lib/usePolled";

// Without a read of the registrations no bot is an organization's.
const noRegistrations = async (): Promise<Registration[]> => [];
const noSeats = async (): Promise<SeatView[]> => [];
const noApplications = async (): ReturnType<typeof readApplications> => ({
  list: [],
});

// The participant standing for an organization's members, as the core
// names it (ADR-0258).
const CORRESPONDENT = "org:";

// The first line of a text that says something, which titles what has
// no title of its own.
const firstLine = (text: string) =>
  text.split("\n").find((line) => line.trim() !== "") ?? "";

// Without a read of the organizations' mail there is none.
const noOrgMail = async (): Promise<OrgMailPage> => ({ mail: [] });

type Tab = "tasks" | "notifications";

// Where no presence is read, no face says how its party stands.
const noPresence: Pick<Core, "presence"> = { presence: async () => [] };

// The messages exchanged with one counterpart, oldest first.
type Thread = { with: string; mails: Mail[]; unread: number };

// A notification: a choice a bot asks, a request for a grant, a message
// and a task no rule allows, which need the owner, a bot's answer in
// Chat, which points there, what a change to a page tells them, or the
// mail an organization's administrator sent to every member, which only
// informs.
type Notice =
  | { ask: Ask }
  | { card: AppCard }
  | { grant: GrantRequest }
  | { held: Sent }
  | { heldTask: HeldTask }
  | { heldComment: HeldComment }
  | { address: SiteAddress }
  | { answer: Conversation }
  | { cowork: document.TaskNotice }
  | { orgMail: OrgMail }
  | { seat: SeatView }
  // The organization's skills that wait for the owner of a seat's bot.
  | { skills: SeatView }
  | { application: Application };

const noticeKey = (notice: Notice) =>
  "ask" in notice
    ? `ask:${notice.ask.id}`
    : "card" in notice
      ? `card:${notice.card.id}`
      : "grant" in notice
        ? `grant:${notice.grant.id}`
        : "held" in notice
          ? `held:${notice.held.id}`
          : "heldTask" in notice
            ? `heldTask:${notice.heldTask.id}`
            : "heldComment" in notice
              ? `heldComment:${notice.heldComment.id}`
              : "address" in notice
                ? `address:${notice.address.host}`
                : "orgMail" in notice
                  ? `orgMail:${notice.orgMail.id}`
                  : "seat" in notice
                    ? `seat:${seatKey(notice.seat)}`
                    : "skills" in notice
                      ? `skills:${seatKey(notice.skills)}`
                      : "application" in notice
                        ? `application:${notice.application.org}/${notice.application.seat.id}`
                        : "cowork" in notice
                          ? `cowork:${notice.cowork.org ?? ""}/${notice.cowork.id}`
                          : `answer:${notice.answer.with}`;

const needsYou = (notice: Notice) =>
  !("answer" in notice) && !("orgMail" in notice) && !("cowork" in notice);

// Why a notification came, from what it is.
type Reason =
  "ask" | "grant" | "held" | "answer" | "orgMail" | "cowork" | "seat";

// Why a page's notice came, from the kind the Cowork names.
const COWORK_REASONS: Record<string, Word> = {
  mentioned: "inbox.reasonMentioned",
  replied: "inbox.reasonReplied",
  assigned: "inbox.reasonAssigned",
  review: "inbox.reasonReview",
  done: "inbox.reasonDone",
};

const REASONS: Record<Reason, Word> = {
  ask: "inbox.reasonAsk",
  grant: "inbox.reasonGrant",
  held: "inbox.reasonHeld",
  answer: "inbox.reasonAnswer",
  orgMail: "inbox.orgMail",
  cowork: "inbox.reasonCowork",
  seat: "inbox.reasonSeat",
};

const reasonOf = (notice: Notice): Reason =>
  "ask" in notice || "card" in notice
    ? "ask"
    : "grant" in notice
      ? "grant"
      : "held" in notice ||
          "heldTask" in notice ||
          "heldComment" in notice ||
          "address" in notice
        ? "held"
        : "orgMail" in notice
          ? "orgMail"
          : "cowork" in notice
            ? "cowork"
            : "seat" in notice || "skills" in notice || "application" in notice
              ? "seat"
              : "answer";

const reasonWord = (notice: Notice): Word =>
  ("cowork" in notice && COWORK_REASONS[notice.cowork.kind]) ||
  REASONS[reasonOf(notice)];

// The threads of an Inbox, one for each counterpart, the latest first.
// The core answers the mail in order, so a later mail ends a later
// thread.
export function threadsOf(mails: readonly Mail[], reader: string): Thread[] {
  const byWith = new Map<string, Thread>();
  for (const mail of mails) {
    const other = mail.sender === reader ? mail.recipient : mail.sender;
    const thread = byWith.get(other) ?? { with: other, mails: [], unread: 0 };
    thread.mails.push(mail);
    if (mail.sender !== reader && !mail.read) thread.unread++;
    // Moved to the end: the Map keeps the order threads were last set.
    byWith.delete(other);
    byWith.set(other, thread);
  }
  return [...byWith.values()].reverse();
}

// How long after an organization did not answer it is read again,
// twice as long each time up to the longest.
const MEMBERS_AGAIN_MS = 2_000;
const MEMBERS_LONGEST_MS = 60_000;

// The names of the members of the organizations whose bots have a task
// or a comment held, by their ID, and which of those one is for are no
// longer
// members. Read until each is named: one that has left, only as often
// as the longest wait.
function useMembers(
  cowork: CoworkCore | undefined,
  registered: Registration[] | undefined,
  // Each bot with something held and whom it is for or mentions.
  held: { bot: string; organization: boolean; to: string[] }[],
) {
  const [names, setNames] = useState<ReadonlyMap<string, string>>(new Map());
  const [gone, setGone] = useState<ReadonlySet<string>>(new Set<string>());
  // Each organization and whom a task of its bot is for, as one string
  // so that the same ones polled again start no read.
  const wanted = JSON.stringify(
    held
      .filter((one) => one.organization)
      .flatMap((one) => {
        const org = registered?.find((of) => of.bot === one.bot)?.organization;
        return org ? one.to.map((to) => [org, to]) : [];
      })
      .sort(),
  );
  useEffect(() => {
    const pairs = JSON.parse(wanted) as [string, string][];
    if (!cowork || pairs.length === 0) return;
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    let backoff = MEMBERS_AGAIN_MS;
    const read = async () => {
      let unanswered = false;
      const left = new Map<string, boolean>();
      await Promise.all(
        [...new Set(pairs.map(([org]) => org))].map((org) =>
          answeredInTime(cowork.coworkSpace(org).people()).then(
            (all) => {
              if (!current) return;
              const here = new Set(all.map((p) => p.id));
              for (const [of, to] of pairs)
                if (of === org) left.set(to, !here.has(to));
              setNames(
                (was) =>
                  new Map([...was, ...all.map((p) => [p.id, p.name] as const)]),
              );
            },
            () => {
              unanswered = true;
            },
          ),
        ),
      );
      if (!current) return;
      setGone((was) => {
        const now = new Set(was);
        for (const [to, out] of left)
          if (out) now.add(to);
          else now.delete(to);
        return now;
      });
      if (unanswered) {
        next = setTimeout(() => void read(), backoff);
        backoff = Math.min(backoff * 2, MEMBERS_LONGEST_MS);
      } else if ([...left.values()].some(Boolean))
        next = setTimeout(() => void read(), MEMBERS_LONGEST_MS);
    };
    void read();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [cowork, wanted]);
  return { names, gone };
}

// Everyone a held comment names: those it brings in, and those its
// words mention who are in the conversation already.
const namedIn = (one: HeldComment) => [
  ...new Set([...(one.mentions ?? []), ...mentionedIn(one.body)]),
];

// Whether a task counts in the person's number, as garam's `counts.yours`
// does: their turn, not put off, and not one they gave themselves, have
// not begun and are asked nothing in.
const counted = (task: document.Task) =>
  task.stage === "yours" &&
  !task.later &&
  (task.questions > 0 ||
    task.status !== "planned" ||
    task.requestedBy.id !== task.assignee.id);

// Without tasks there are no notices of a page.
const noNotices = async (): Promise<InboxNotices | undefined> => undefined;

// The Inbox: the tasks that name the person, and notifications, what
// needs the owner pinned on top, with the messages under them, one
// thread for each counterpart. The owner reads a bot's own Inbox too,
// without marking or answering it. composing shows a new message being
// written; openChat opens a bot's chat at a message, and openCowork a
// page of a space's Cowork.
export function Inbox(props: Parameters<typeof InboxOf>[0]) {
  // What one account read is not kept for the next.
  return <InboxOf key={props.account ?? ""} {...props} />;
}

function InboxOf({
  core,
  organizations = NO_ORGANIZATIONS,
  composing = false,
  setComposing = () => {},
  openChat,
  orgMail = noOrgMail,
  olderOrgMail = noOrgMail,
  orgMailOf,
  seats,
  keeper,
  linked,
  onLinked,
  review = false,
  registrations = noRegistrations,
  cowork,
  account,
  openCowork,
  openLink = () => {},
  newBot = () => {},
  openAccounts = () => {},
}: {
  core: HubCore & Partial<Pick<Core, "presence">>;
  // Goes to making a bot.
  newBot?: () => void;
  // Goes to Settings' AI accounts.
  openAccounts?: () => void;
  // The Cowork the tasks and the notices of pages are read from;
  // without tasks in it, neither is shown.
  cowork?: CoworkCore;
  // Who is signed in.
  account?: string;
  openCowork?: (space: string, page: string, comment?: string) => void;
  // Opens an address outside the app.
  openLink?: (url: string) => void;
  // Reads the newest page of the mail the organizations sent to every
  // member.
  orgMail?: () => Promise<OrgMailPage>;
  // Reads the page of older mail the token of the last page read names.
  olderOrgMail?: (pageToken: string) => Promise<OrgMailPage>;
  // Reads the newest page of one organization's mail.
  orgMailOf?: (org: string) => Promise<OrgMailPage>;
  // Opens on the notifications, where the applications to review are.
  review?: boolean;
  // The seats of the organizations, and their answers; without it no
  // request for one is shown.
  seats?: SeatCore;
  // Reads and answers the applications for the seats the person keeps;
  // without it none is shown.
  keeper?: Core;
  // The request a garam:// address named, which is opened where it is
  // the person's, and told of once looked for.
  linked?: SeatLink;
  onLinked?: (link: SeatLink) => void;
  // This PC's registrations, which say whose bot each registered one is.
  registrations?: () => Promise<Registration[]>;
  // The organizations this PC joined, for the organization of a message.
  organizations?: OrganizationNames;
  composing?: boolean;
  setComposing?: (composing: boolean) => void;
  openChat?: (participant: string, message: string) => void;
}) {
  const format = useFormat();
  const t = useT();
  const participants = usePolled(core.participants).data;
  const names = nameOf(participants);
  const bots = useMemo(
    () => participants?.filter((one) => one.kind === Kind.KindBot) ?? [],
    [participants],
  );
  const isBot = (id: string) => bots.some((one) => one.id === id);
  // Whose Inbox is shown: the owner's, or a bot's.
  const [box, setBox] = useHanded<string>("inbox.box", OWNER);
  const mine = box === OWNER;
  const read = useCallback(() => core.exchanged(box), [core, box]);
  const { data: mails, failure, refresh } = usePolled(read);
  const held = usePolled(core.heldMessages);
  const heldTasks = usePolled(core.heldTasks);
  const heldComments = usePolled(core.heldComments);
  const addresses = usePolled(core.siteAddresses);
  // What came of the last decision of a held task or comment.
  const [taskSaid, setTaskSaid] = useState<string>();
  const grants = usePolled(core.grantRequests);
  const asks = usePolled(core.ownerAsks);
  // The cards that wait, of this PC's bots and of cluster bots.
  const cards = usePolled(
    useCallback(async () => (await core.openCards()).map(drawnCard), [core]),
  );
  const orgCards = usePolled(
    useCallback(async () => (await core.orgCards()).map(drawnCard), [core]),
    LIST_EVERY,
  );
  const { refresh: refreshCards } = cards;
  const { refresh: refreshOrgCards } = orgCards;
  const cardAnswered = useCallback(() => {
    refreshCards();
    refreshOrgCards();
  }, [refreshCards, refreshOrgCards]);
  const cardPort = useCardPort(core, cardAnswered);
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
  // The pages older than the newest, which polling does not replace,
  // and the token of the page after the last of them; until one is read
  // the newest page's token names the next.
  const [olderMails, setOlderMails] = useState<OrgMail[]>([]);
  const [olderNext, setOlderNext] = useState<{ token?: string }>();
  // How the organizations went on the older pages.
  const [olderReads, setOlderReads] = useState<OrgRead[]>([]);
  const [olderFailure, setOlderFailure] = useState<string>();
  const newestMails = orgMails.data?.mail ?? [];
  const nextToken = olderNext ? olderNext.token : orgMails.data?.nextPageToken;
  const heldIds = new Set(newestMails.map((one) => one.id));
  const heldMails = [
    ...newestMails,
    ...olderMails.filter((one) => !heldIds.has(one.id)),
  ].sort(latestMail);
  const showOlder = async () => {
    if (!nextToken) return;
    try {
      const page = await olderOrgMail(nextToken);
      setOlderMails((all) => [...all, ...page.mail]);
      setOlderNext({ token: page.nextPageToken });
      setOlderReads((all) => joinReads(all, page.orgs));
      setOlderFailure(undefined);
    } catch (error) {
      setOlderFailure(error instanceof Error ? error.message : String(error));
    }
  };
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
  const spaceName = useSpaceName();
  const [tab, setTab] = useHanded<Tab>(
    "inbox.tab",
    calls && !review ? "tasks" : "notifications",
  );
  const [selected, setSelected] = useHanded<string>("inbox.selected");
  const [others, setOthers] = useHanded("inbox.others", false);
  const [markFailure, setMarkFailure] = useState<string>();

  // Why the notice of a comment last pressed opened no page.
  const [unopened, setUnopened] = useState<string>();
  const pressed = useRef("");
  // An answer that comes once the Inbox is left moves no screen.
  useEffect(
    () => () => {
      pressed.current = "";
    },
    [],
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
  const orgsOfTasks = tasks.open.data?.tasks ?? [];
  // The organizations to narrow to: those garam names, or those of
  // what is listed where it names none.
  const named = new Map<string, string>(
    reads.length > 0
      ? reads.map((one) => [one.org, one.name])
      : [
          ...orgsOfTasks.flatMap((one) =>
            one.org ? [[one.org, one.orgName || one.org] as const] : [],
          ),
          ...heldMails.map(
            (one) => [one.organization, one.organizationName] as const,
          ),
          ...(orgCards.data ?? []).map(
            (one) => [one.org, one.orgName || one.org] as const,
          ),
        ],
  );
  const filtered = [...named].map(([id, name]) => ({
    id,
    name,
    yours: orgsOfTasks.filter((one) => one.org === id && counted(one)).length,
  }));
  const [chosenOrg, setOnly] = useHanded<string>("inbox.org");
  const only = mine && named.has(chosenOrg ?? "") ? chosenOrg : undefined;
  const inOrg = (list: typeof tasks.open) =>
    only && list.data
      ? {
          ...list,
          data: {
            ...list.data,
            tasks: list.data.tasks.filter((one) => one.org === only),
          },
        }
      : list;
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
  const listedTasks = {
    ...tasks,
    narrowed: !!only,
    open: inOrg(tasks.open),
    done: inOrg(tasks.done),
  };
  const listed = only
    ? notices.filter(
        (one) =>
          ("cowork" in one && one.cowork.org === only) ||
          ("card" in one && one.card.org === only) ||
          ("orgMail" in one && one.orgMail.organization === only) ||
          ("seat" in one && one.seat.organization === only) ||
          ("skills" in one && one.skills.organization === only) ||
          ("application" in one && one.application.org === only),
      )
    : notices;
  const retry = (org: string) => {
    alone.retry(org);
    // What an older page lacked is read by going back over the pages.
    if (olderReads.some((one) => one.org === org && unreadOrg(one))) {
      setOlderMails([]);
      setOlderNext(undefined);
      setOlderReads([]);
    }
  };
  const waiting = notices.filter(needsYou).length;
  const unreadThreads = threads.filter((one) => one.unread > 0).length;
  const unreadPages = notices.filter(
    (one) => "cowork" in one && !one.cowork.read,
  ).length;

  // Who a row or a head is from. An organization is told from what the
  // PC holds alone: its correspondent, the registration of a bot, or the
  // tag of a message. Where it holds none, a note says whose the sender
  // is, or that the organization is not known; a bot waits for the
  // registrations before it is called the reader's own. A sender the
  // server did not find in the organization is shown with neither, and a
  // correspondent, which is named by its organization, without its name.
  const from = (
    id: string,
    mail?: string,
    standing?: Standing,
  ): { sender?: string; organization?: string; note?: string } => {
    const correspondent = id.startsWith(CORRESPONDENT);
    if (folded(standing)) {
      return { sender: correspondent ? undefined : names(id) };
    }
    if (correspondent) {
      const slug = id.slice(CORRESPONDENT.length);
      return { organization: organizations.get(slug) ?? names(id) };
    }
    const registration = registered?.find(
      (one) => one.bot === id && one.state === RegistrationState.StateActive,
    );
    const organization = registration
      ? organizations.get(registration.organization)
      : mail
        ? tagNames(tags, mail, organizations).join(", ")
        : undefined;
    if (organization) return { sender: names(id), organization };
    const own = !registration && isBot(id);
    const note =
      id === OWNER
        ? t("inbox.you")
        : own
          ? registered && t("inbox.myBot")
          : t("inbox.unknownOrg");
    return { sender: names(id), note };
  };

  const counterpart = (id: string): Counterpart => ({
    id,
    name: names(id),
    bot: isBot(id),
    who: isBot(id)
      ? t("inbox.yourBot")
      : id === OWNER
        ? t("inbox.you")
        : t("inbox.outside"),
  });

  const members = useMembers(cowork, registered, [
    ...(heldTasks.data ?? []).map((one) => ({ ...one, to: [one.to] })),
    ...(heldComments.data ?? []).map((one) => ({
      ...one,
      to: namedIn(one),
    })),
  ]);
  // Whom something held is for or mentions: a member of the bot's
  // organization, absent until read, or a participant on this PC.
  const nameHeld = (organization: boolean, id: string) =>
    organization
      ? members.names.get(id)
      : id === OWNER
        ? t("inbox.you")
        : participants?.find((one) => one.id === id)?.name;
  const hasLeft = (organization: boolean, id: string) =>
    organization && members.gone.has(id);
  // What stands for one with no name here.
  const noName = (organization: boolean, id: string) =>
    t(hasLeft(organization, id) ? "heldTask.left" : "heldTask.unnamed");
  const toName = (one: HeldTask) => nameHeld(one.organization, one.to);
  // Whom a held comment mentions, and why it can't be approved: one of
  // them has left, or is not named.
  const mentioned = (one: HeldComment) =>
    (one.mentions ?? [])
      .map(
        (id) => nameHeld(one.organization, id) ?? noName(one.organization, id),
      )
      .join(", ");
  const unmentionable = (one: HeldComment) => {
    const all = namedIn(one);
    if (all.some((id) => hasLeft(one.organization, id)))
      return t("heldComment.leftNote");
    if (all.some((id) => !nameHeld(one.organization, id)))
      return t("heldComment.unnamedNote");
    return undefined;
  };
  // The space of a held comment's page: empty for the person's own.
  const spaceOf = (one: HeldComment) =>
    one.organization
      ? registered?.find((of) => of.bot === one.bot)?.organization
      : "";

  const noticeSender = (one: Notice) =>
    "ask" in one
      ? one.ask.bot
      : "card" in one
        ? one.card.bot
        : "grant" in one
          ? one.grant.principal
          : "held" in one
            ? one.held.sender
            : "heldTask" in one
              ? one.heldTask.bot
              : "heldComment" in one
                ? one.heldComment.bot
                : "address" in one
                  ? one.address.host
                  : "orgMail" in one
                    ? one.orgMail.organization
                    : "seat" in one
                      ? one.seat.organization
                      : "skills" in one
                        ? one.skills.organization
                        : "application" in one
                          ? one.application.org
                          : "cowork" in one
                            ? one.cowork.by.id
                            : one.answer.with;
  const noticeFrom = (one: Notice) => {
    const id = noticeSender(one);
    if ("cowork" in one) {
      const { by } = one.cowork;
      const name = by.name || t("inbox.unknownSender");
      return {
        sender: name,
        organization: spaceName(one.cowork),
        note: undefined,
        avatar: (
          <PartyFace status={standingOf(one.cowork.org, by.id)} bot={by.bot}>
            <Avatar id={id} bot={by.bot} name={name} look={by.look} />
          </PartyFace>
        ),
      };
    }
    if ("address" in one)
      return {
        sender: id,
        organization: undefined,
        note: undefined,
        avatar: <Avatar id={id} bot={false} name={id} />,
      };
    // A cluster bot is named by the platform, which lists its cards.
    if ("card" in one && one.card.org) {
      const name = one.card.botName || names(id);
      return {
        sender: name,
        organization: one.card.orgName || one.card.org,
        note: undefined,
        avatar: <Avatar id={id} bot name={name} />,
      };
    }
    if ("seat" in one || "skills" in one || "application" in one) {
      const name = organizations.get(id) ?? id;
      return {
        sender: name,
        organization: undefined,
        note: undefined,
        avatar: <Avatar id={id} bot={false} name={name} />,
      };
    }
    const who: ReturnType<typeof from> =
      "orgMail" in one
        ? {
            sender: one.orgMail.senderName,
            organization: one.orgMail.organizationName,
          }
        : from(id, "answer" in one ? one.answer.last.id : undefined);
    const name = who.sender ?? who.organization ?? "?";
    const avatar = (
      <PartyFace status={standingOf(undefined, id)} bot={isBot(id)}>
        <Avatar id={id} bot={isBot(id)} name={name} />
      </PartyFace>
    );
    return { ...who, avatar };
  };
  const threadHead = (of: Thread) => {
    const received = [...of.mails].reverse().find((one) => one.sender !== box);
    const who = from(
      of.with,
      of.mails[of.mails.length - 1].id,
      received?.standing,
    );
    const name = who.sender ?? who.organization ?? t("inbox.unknownSender");
    return (
      <DetailHead
        avatar={<Avatar id={of.with} bot={isBot(of.with)} name={name} />}
        name={name}
        organization={who.sender ? who.organization : undefined}
        note={who.note}
        standing={received?.standing}
      />
    );
  };

  // Focus follows what is opened, into the screen's section.
  const pane = useRef<HTMLElement>(null);
  const opened = useRef(false);
  // The pane draws its focus ring only where the keyboard moved focus
  // there.
  const [byPointer, setByPointer] = useState(false);
  useEffect(() => {
    if (opened.current) pane.current?.focus();
  }, [selected, composing]);

  const open = (key: string, pointer: boolean) => {
    pressed.current = key;
    setByPointer(pointer);
    opened.current = true;
    setComposing(false);
    setSelected(key);
    setMarkFailure(undefined);
    setTaskSaid(undefined);
  };
  const markThread = (thread: Thread) => {
    const unread = thread.mails.filter(
      (one) => one.sender !== OWNER && !one.read,
    );
    if (unread.length === 0) return;
    setMarkFailure(undefined);
    Promise.all(unread.map((one) => core.markRead(one.id))).then(
      refresh,
      (error) =>
        setMarkFailure(t("inbox.markFailed", { reason: message(error) })),
    );
  };
  const openThread = (thread: Thread, pointer: boolean) => {
    open(`thread:${thread.with}`, pointer);
    if (mine) markThread(thread);
  };
  // Opens the page at the conversation a comment's notice names, once
  // the page is read: permission is asked at each read (ADR-0379
  // decision 8).
  const openConversation = (one: Notice) => {
    pressed.current = noticeKey(one);
    setUnopened(undefined);
    if (!("cowork" in one) || !cowork || !openCowork) return;
    const { org = "", page, thread } = one.cowork;
    if (!page || !thread) return;
    answeredInTime(cowork.coworkSpace(org).pages.get(page)).then(
      () => {
        if (pressed.current === noticeKey(one)) openCowork(org, page, thread);
      },
      (error: unknown) => {
        if (pressed.current === noticeKey(one))
          setUnopened(t("inbox.pageUnopened", { reason: message(error, t) }));
      },
    );
  };
  const markNotice = (one: Notice) => {
    if (!("cowork" in one) || one.cowork.read || !calls) return;
    answeredInTime(
      calls.readNotice(!!one.cowork.fromServer, one.cowork.id),
    ).then(pageNotices.refresh, (error) =>
      setMarkFailure(t("inbox.markFailed", { reason: message(error) })),
    );
  };
  const openNotice = (one: Notice, pointer: boolean) => {
    open(noticeKey(one), pointer);
    openConversation(one);
    markNotice(one);
  };
  // Opens a page's notice where it was said.
  const openPage = (one: Notice) => {
    if (!("cowork" in one) || !openCowork) return;
    if (one.cowork.thread) openConversation(one);
    else openCowork(one.cowork.org ?? "", one.cowork.page ?? "");
  };
  const chatAction = (bot: string, message: string): RowAction => ({
    key: "chat",
    label: t("inbox.chatWith", { name: names(bot) }),
    icon: MessageCircleIcon,
    quick: true,
    run: () => openChat?.(bot, message),
  });
  const readAction = (run: () => void): RowAction => ({
    key: "read",
    label: t("inbox.markRead"),
    icon: CheckIcon,
    quick: true,
    run,
  });
  const noticeActions = (one: Notice): RowAction[] => {
    if ("answer" in one)
      return openChat ? [chatAction(one.answer.with, one.answer.last.id)] : [];
    if (!("cowork" in one)) return [];
    return [
      ...(openCowork && one.cowork.page
        ? [
            {
              key: "cowork",
              label: t("inbox.openInCowork"),
              icon: ExternalLinkIcon,
              quick: true,
              run: () => openPage(one),
            },
          ]
        : []),
      ...(!one.cowork.read && calls ? [readAction(() => markNotice(one))] : []),
    ];
  };
  const threadActions = (of: Thread): RowAction[] => [
    ...(mine && of.unread > 0 ? [readAction(() => markThread(of))] : []),
    ...(mine && openChat && isBot(of.with) ? [chatAction(of.with, "")] : []),
  ];
  // The address is only matched against the person's own requests, so
  // one that names no such request shows the Inbox and no more
  // (ADR-0426). Another organization's is shown narrowed to it, which
  // changes no organization the person is working in.
  const looked = useRef<SeatLink>(undefined);
  useEffect(() => {
    if (!seats || !linked || looked.current === linked) return;
    looked.current = linked;
    const before = pressed.current;
    void seats
      .seats()
      .then((list) => {
        const seat = list.find(
          (one) =>
            seatWaits(one) &&
            one.organization === linked.organization &&
            one.request?.id === linked.request,
        );
        // Something else opened meanwhile stays open.
        if (!seat || !organizations.has(seat.organization)) return;
        if (pressed.current !== before) return;
        chooseBox(OWNER);
        setOnly(seat.organization);
        open(noticeKey({ seat }), false);
        seatsRead.refresh();
      })
      .catch(() => {})
      .finally(() => onLinked?.(linked));
  }, [linked, seats]);
  const chooseBox = (id: string) => {
    setBox(id);
    setTab("notifications");
    setSelected(undefined);
    setOthers(false);
    setComposing(false);
    opened.current = false;
  };

  const thread = threads.find((one) => selected === `thread:${one.with}`);
  const notice = notices.find((one) => selected === noticeKey(one));
  const openTasks = tasks.open.data?.tasks ?? [];
  const found = [...openTasks, ...(tasks.done.data?.tasks ?? [])].find(
    (one) => selected === taskKey(one),
  );
  // The task last found, which stays open over a read the organizations
  // did not answer, with what is being written in it.
  const [seen, setSeen] = useState(found);
  if (found && found !== seen) setSeen(found);
  const unread = tasks.open.data?.orgsUnread || tasks.done.data?.orgsUnread;
  const task =
    found ?? (unread && seen && selected === taskKey(seen) ? seen : undefined);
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
  const shown: Tab = mine ? tab : "notifications";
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
  // A list not yet read has no number: its none is not known.
  const tabOf = (key: Tab, label: string, count: number, read: boolean) => ({
    key,
    label,
    count: count > 0 || read ? `${count}${partial ? "+" : ""}` : undefined,
  });
  // With nothing in the list shown there is nothing to choose, and the
  // list's own line says so; the pane beside it stays blank.
  const nothing =
    shown === "tasks"
      ? !!tasks.open.data && openTasks.length === 0 && !tasks.doneOpen
      : !!mails &&
        threads.length === 0 &&
        (!mine || (noticesRead && notices.length === 0));

  // A seat's bot by the name the owner knows it by.
  const botAt = (seat: SeatView) =>
    ownBots.find((one) => one.id === seat.bot)?.name ?? seat.terms.name;
  const noticeRow = (one: Notice) => {
    const shownAs = noticeFrom(one);
    if ("skills" in one)
      return (
        <SkillsProvider env={skillsEnv}>
          <SkillsWaitingRow
            current={selected === noticeKey(one) && !composing}
            open={(pointer) => openNotice(one, pointer)}
            more={t("inbox.more.row")}
            bot={botAt(one.skills)}
            count={one.skills.skillsWaiting}
            organization={shownAs.sender}
            reason={t(reasonWord(one))}
            mark={t("inbox.needs")}
          />
        </SkillsProvider>
      );
    if ("card" in one)
      return (
        <InboxCardRow
          current={selected === noticeKey(one) && !composing}
          open={(pointer) => openNotice(one, pointer)}
          more={t("inbox.more.row")}
          card={one.card}
          bot={shownAs.sender ?? names(one.card.bot)}
          avatar={shownAs.avatar}
          organization={shownAs.organization}
          time={
            <time dateTime={one.card.askedAt}>
              {sentWhen(one.card.askedAt, new Date(), format)}
            </time>
          }
          mark={t("inbox.needs")}
        />
      );
    const at =
      "ask" in one
        ? one.ask.askedAt
        : "grant" in one
          ? one.grant.askedAt
          : "held" in one
            ? one.held.sentAt
            : "heldTask" in one
              ? one.heldTask.heldAt
              : "heldComment" in one
                ? one.heldComment.heldAt
                : "address" in one
                  ? // It says no time.
                    ""
                  : "orgMail" in one
                    ? one.orgMail.sentAt
                    : "seat" in one
                      ? seatAt(one.seat)
                      : "application" in one
                        ? // The platform says no time of an application.
                          ""
                        : "cowork" in one
                          ? one.cowork.at
                          : one.answer.last.sentAt;
    return (
      <Row
        current={selected === noticeKey(one) && !composing}
        open={(pointer) => openNotice(one, pointer)}
        actions={noticeActions(one)}
        avatar={shownAs.avatar}
        title={
          "ask" in one
            ? one.ask.offer
              ? t("ask.apply", {
                  bot: one.ask.offer.bot,
                  organization: one.ask.offer.organization,
                  name: one.ask.offer.name,
                })
              : firstLine(one.ask.question)
            : "grant" in one
              ? grantAsk(one.grant, names, connectorName, t)
              : "heldTask" in one
                ? t(
                    one.heldTask.move === Move.MoveAsk
                      ? "heldTask.ask"
                      : "heldTask.assign",
                    {
                      bot: names(one.heldTask.bot),
                      to:
                        toName(one.heldTask) ??
                        noName(one.heldTask.organization, one.heldTask.to),
                    },
                  )
                : "heldComment" in one
                  ? t(
                      one.heldComment.thread
                        ? "heldComment.reply"
                        : "heldComment.new",
                      {
                        bot: names(one.heldComment.bot),
                        to: mentioned(one.heldComment),
                      },
                    )
                  : "address" in one
                    ? addressTitle(one.address, t)
                    : "held" in one
                      ? t("held.wants", {
                          sender: names(one.held.sender),
                          recipient: names(one.held.recipient),
                        })
                      : "orgMail" in one
                        ? one.orgMail.subject
                        : "application" in one
                          ? t("seat.applied.subject", {
                              member: one.application.seat.request!.member,
                              name: one.application.seat.name,
                            })
                          : "seat" in one
                            ? t(
                                one.seat.state === "filled"
                                  ? "seat.request.changed"
                                  : "seat.request.subject",
                                {
                                  organization:
                                    shownAs.sender ?? one.seat.organization,
                                  name: one.seat.terms.name,
                                },
                              )
                            : "cowork" in one
                              ? one.cowork.title || t("inbox.untitled")
                              : firstLine(one.answer.last.body)
        }
        sender={shownAs.sender}
        organization={shownAs.organization}
        org={
          "cowork" in one
            ? one.cowork.org
            : "orgMail" in one
              ? one.orgMail.organization
              : "seat" in one
                ? one.seat.organization
                : "application" in one
                  ? one.application.org
                  : undefined
        }
        note={shownAs.note}
        reason={t(reasonWord(one))}
        sentAt={at}
        when={at ? sentWhen(at, new Date(), format) : ""}
        dot={
          needsYou(one)
            ? t("inbox.needs")
            : "cowork" in one && !one.cowork.read
              ? t("inbox.unread")
              : undefined
        }
      />
    );
  };
  // Nothing has come at all: the screen is its name and one line.
  const empty =
    mine &&
    !composing &&
    !only &&
    !partial &&
    !readFailure &&
    !lock.locked &&
    !taskSaid &&
    !markFailure &&
    noticesRead &&
    notices.length === 0 &&
    !!mails &&
    threads.length === 0 &&
    failedOrgs.length === 0 &&
    !nextToken &&
    (!calls ||
      (!!tasks.open.data &&
        openTasks.length === 0 &&
        !tasks.open.data.counts.done &&
        !tasks.doneOpen));

  // The other boxes of this PC, which the owner may read.
  const otherBoxes = mine && bots.length > 0 && (
    <div className="mt-auto border-t">
      <button
        type="button"
        aria-expanded={others}
        onClick={() => setOthers(!others)}
        className="flex w-full items-center gap-2 px-4 py-3 text-left text-sm text-muted-foreground hover:bg-muted/60"
      >
        <span className="flex-1">{t("inbox.otherInboxes")}</span>
        {others ? (
          <ChevronUpIcon aria-hidden className="size-4" />
        ) : (
          <ChevronRightIcon aria-hidden className="size-4" />
        )}
      </button>
      {others && (
        <ul aria-label={t("inbox.otherInboxes")} className="flex flex-col pb-2">
          {bots.map((bot) => (
            <li key={bot.id}>
              <button
                type="button"
                onClick={() => chooseBox(bot.id)}
                className="flex h-9 w-full items-center gap-2 px-4 text-left text-sm hover:bg-muted/60"
              >
                <HubAvatar id={bot.id} size={24} />
                <span className="min-w-0 flex-1 truncate">
                  {t("inbox.botsInbox", { name: bot.name })}
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );

  const heading = (
    <InboxTabs
      title={t("inbox.parts")}
      label={t("inbox.parts")}
      shown={shown}
      show={setTab}
      tabs={
        mine
          ? [
              ...(calls
                ? [
                    tabOf(
                      "tasks",
                      t("inbox.tasks"),
                      tasks.open.data?.counts.yours ?? 0,
                      !!tasks.open.data,
                    ),
                  ]
                : []),
              tabOf(
                "notifications",
                t("inbox.notifications"),
                waiting + unreadThreads + unreadPages,
                noticesRead,
              ),
            ]
          : []
      }
    >
      <Button
        variant="ghost"
        size="icon-xs"
        aria-label={t("inbox.newMessage")}
        title={t("inbox.newMessage")}
        aria-pressed={composing}
        onClick={() => setComposing(!composing)}
      >
        <PencilIcon aria-hidden />
      </Button>
    </InboxTabs>
  );

  if (empty)
    return (
      <div className="flex min-h-0 flex-1 flex-col">
        <div className="w-full max-w-80 px-2 min-[1100px]:max-w-105">
          {heading}
        </div>
        <InboxEmpty line={t("inbox.empty")} />
        {otherBoxes}
      </div>
    );

  return (
    <div className="flex min-h-0 flex-1">
      <InColumn pane="flex w-80 shrink-0 flex-col overflow-y-auto border-r min-[1100px]:w-105">
        <div className="flex min-h-full flex-col px-2">
          {heading}
          <div className="flex flex-col gap-2 px-3 pb-1 empty:hidden">
            {!mine && (
              <div className="flex items-center gap-2 rounded-lg bg-muted px-2 py-1.5 text-xs">
                <span className="min-w-0 flex-1 truncate font-semibold">
                  {t("inbox.botsInbox", { name: names(box) })}
                </span>
                <button
                  type="button"
                  onClick={() => chooseBox(OWNER)}
                  className="shrink-0 font-semibold text-brand hover:underline"
                >
                  {t("inbox.backToYours")}
                </button>
              </div>
            )}
            {/* A locked personal Cowork adds no task and nothing held. */}
            {mine && lock.locked && (
              <p role="status" className="text-xs text-muted-foreground">
                {t(`error.${lock.locked}` as Word)}
              </p>
            )}
            {mine && (
              <OrgFilter
                orgs={filtered}
                total={tasks.open.data?.counts.yours ?? 0}
                only={only}
                choose={setOnly}
              />
            )}
            {mine &&
              failedOrgs.map((one) => (
                <OrgUnread
                  key={one.org}
                  name={one.name}
                  retry={() => retry(one.org)}
                />
              ))}
            {taskSaid && (
              <p role="alert" className="text-xs text-danger">
                {taskSaid}
              </p>
            )}
            {readFailure && (
              <p role="alert" className="text-xs text-danger">
                {t("inbox.readFailed", { reason: readFailure })}
              </p>
            )}
          </div>
          {shown === "tasks" ? (
            <TaskRows
              tasks={listedTasks}
              standingOf={standingOf}
              current={composing ? undefined : selected}
              open={open}
              participants={participants ?? []}
              openCowork={openCowork}
            />
          ) : (
            <>
              {mine && (
                <NoticeList
                  label={t("inbox.notifications")}
                  loading={!readFailure && <RowsLoading />}
                  empty={t("inbox.noNotifications")}
                  headings={{
                    needsYou: t("inbox.needs"),
                    earlier: t("inbox.earlier"),
                  }}
                  rows={
                    noticesRead
                      ? listed.map((one) => ({
                          key: noticeKey(one),
                          needsYou: needsYou(one),
                          row: noticeRow(one),
                        }))
                      : undefined
                  }
                  more={
                    <>
                      {olderFailure && (
                        <li
                          role="alert"
                          className="px-4 py-2 text-sm text-destructive"
                        >
                          {olderFailure}
                        </li>
                      )}
                      {nextToken && (
                        <li className="px-4 py-2">
                          <Button
                            variant="outline"
                            size="sm"
                            onClick={showOlder}
                          >
                            {t("inbox.orgMailOlder")}
                          </Button>
                        </li>
                      )}
                    </>
                  }
                />
              )}
              {mine && !only && (
                <>
                  <InboxRule />
                  <InboxGroupHeading label={t("inbox.messages")} />
                </>
              )}
              {!only && (
                <NoticeList
                  label={t("inbox.messages")}
                  loading={!failure && <RowsLoading />}
                  empty={t("inbox.noMessages")}
                  rows={
                    mails
                      ? threads.map((one) => {
                          const last = one.mails[one.mails.length - 1];
                          const received = [...one.mails]
                            .reverse()
                            .find((mail) => mail.sender !== box);
                          const who = from(
                            one.with,
                            last.id,
                            received?.standing,
                          );
                          return {
                            key: one.with,
                            row: (
                              <Row
                                current={
                                  selected === `thread:${one.with}` &&
                                  !composing
                                }
                                open={(pointer) => openThread(one, pointer)}
                                actions={threadActions(one)}
                                avatar={
                                  <Avatar
                                    id={one.with}
                                    bot={isBot(one.with)}
                                    name={who.sender ?? who.organization ?? "?"}
                                  />
                                }
                                // One from outside, or from a sender
                                // the server could not tell, opens
                                // before it is read.
                                title={
                                  folded(last.standing)
                                    ? t("inbox.showMessage")
                                    : firstLine(last.body)
                                }
                                {...who}
                                standing={received?.standing}
                                sentAt={last.sentAt}
                                when={sentWhen(last.sentAt, new Date(), format)}
                                dot={
                                  one.unread > 0 ? t("inbox.unread") : undefined
                                }
                              />
                            ),
                          };
                        })
                      : undefined
                  }
                />
              )}
            </>
          )}
          {otherBoxes}
        </div>
      </InColumn>
      <section
        ref={pane}
        tabIndex={-1}
        aria-label={t("inbox.opened")}
        className={`flex min-h-0 min-w-0 flex-1 flex-col outline-none ${byPointer ? "focus-visible:ring-0" : ""}`}
        // Escape puts a new message away, as a dialog's would; not one
        // that cancels an input method's composition, nor one a popup
        // inside already took.
        onKeyDown={(event) => {
          if (
            event.key !== "Escape" ||
            !composing ||
            event.defaultPrevented ||
            event.nativeEvent.isComposing ||
            event.keyCode === 229
          ) {
            return;
          }
          setComposing(false);
        }}
      >
        {markFailure && (
          <p role="alert" className="px-7 pt-3 text-xs text-danger">
            {markFailure}
          </p>
        )}
        {composing ? (
          <NewMessage
            bots={bots}
            counterpart={counterpart}
            send={async (to, body) => {
              await core.sendMail(to, body, "");
              refresh();
              setComposing(false);
              setTab("notifications");
              setSelected(`thread:${to}`);
            }}
          />
        ) : shown === "tasks" && task && calls && cowork ? (
          <TaskPane
            key={taskKey(task)}
            core={{ ...cowork, tasks: calls }}
            task={task}
            viewer={tasks.viewers.get(task.org ?? "")}
            standingOf={standingOf}
            account={account}
            openCowork={openCowork}
            openLink={openLink}
            changed={tasks.refresh}
            participants={participants ?? []}
            newBot={newBot}
            openChat={openChat && ((bot) => openChat(bot, ""))}
          />
        ) : thread ? (
          <InboxThread
            key={`${box}/${thread.with}`}
            other={counterpart(thread.with)}
            head={threadHead(thread)}
            mails={thread.mails}
            reader={box}
            organizationsOf={(id) => tagNames(tags, id, organizations)}
            reply={
              mine
                ? async (body, repliedTo) => {
                    await core.sendMail(thread.with, body, repliedTo);
                    refresh();
                  }
                : undefined
            }
            chat={
              mine && isBot(thread.with) && openChat
                ? () => openChat(thread.with, "")
                : undefined
            }
          />
        ) : notice && "card" in notice ? (
          <div className="flex h-full min-h-0 flex-col">
            <InboxCardPane
              key={notice.card.id}
              card={notice.card}
              bot={noticeFrom(notice).sender ?? names(notice.card.bot)}
              avatar={noticeFrom(notice).avatar}
              organization={noticeFrom(notice).organization}
              port={cardPort}
              openChat={() => openChat?.(notice.card.bot, "")}
            />
          </div>
        ) : notice ? (
          <div className="flex h-full min-h-0 flex-col">
            <DetailHead
              avatar={noticeFrom(notice).avatar}
              name={
                noticeFrom(notice).sender ??
                noticeFrom(notice).organization ??
                ""
              }
              organization={
                noticeFrom(notice).sender
                  ? noticeFrom(notice).organization
                  : undefined
              }
              note={noticeFrom(notice).note}
            />
            <InboxReading>
              {"ask" in notice && (
                <OwnerAsk
                  key={notice.ask.id}
                  core={core}
                  ask={notice.ask}
                  name={names(notice.ask.bot)}
                  done={asks.refresh}
                  reply={openChat && ((bot) => openChat(bot, ""))}
                />
              )}
              {"grant" in notice && (
                <GrantAsk
                  key={notice.grant.id}
                  core={core}
                  request={notice.grant}
                  title={grantAsk(notice.grant, names, connectorName, t)}
                  done={grants.refresh}
                />
              )}
              {"held" in notice && (
                <HeldMessage
                  key={notice.held.id}
                  core={core}
                  held={notice.held}
                  names={names}
                  done={held.refresh}
                  leave={() => setSelected(undefined)}
                />
              )}
              {"heldTask" in notice && (
                <HeldTaskRequest
                  key={notice.heldTask.id}
                  core={core}
                  held={notice.heldTask}
                  bot={names(notice.heldTask.bot)}
                  to={toName(notice.heldTask)}
                  noName={noName(
                    notice.heldTask.organization,
                    notice.heldTask.to,
                  )}
                  left={hasLeft(
                    notice.heldTask.organization,
                    notice.heldTask.to,
                  )}
                  said={setTaskSaid}
                  done={heldTasks.refresh}
                  leave={() => setSelected(undefined)}
                />
              )}
              {"heldComment" in notice && (
                <HeldCommentRequest
                  key={notice.heldComment.id}
                  core={core}
                  comments={cowork?.comments}
                  space={spaceOf(notice.heldComment)}
                  held={notice.heldComment}
                  bot={names(notice.heldComment.bot)}
                  to={mentioned(notice.heldComment)}
                  unsendable={unmentionable(notice.heldComment)}
                  mention={(id) =>
                    nameHeld(notice.heldComment.organization, id) ??
                    noName(notice.heldComment.organization, id)
                  }
                  said={setTaskSaid}
                  done={heldComments.refresh}
                  leave={() => setSelected(undefined)}
                />
              )}
              {"address" in notice && (
                <SiteAddressNotice
                  key={notice.address.host}
                  core={core}
                  one={notice.address}
                  head="h1"
                  done={addresses.refresh}
                />
              )}
              {"orgMail" in notice && <OrgMailRead mail={notice.orgMail} />}
              {"application" in notice && seatPort && (
                <SeatApplication
                  key={noticeKey(notice)}
                  env={seatsEnv}
                  port={seatPort}
                  org={notice.application.org}
                  organization={
                    organizations.get(notice.application.org) ??
                    notice.application.org
                  }
                  seat={notice.application.seat}
                  done={() => {
                    applications.refresh();
                    dispatchEvent(new Event(SEATS_CHANGED));
                  }}
                />
              )}
              {"seat" in notice && seats && (
                <InboxSeat
                  key={seatKey(notice.seat)}
                  core={seats}
                  seat={notice.seat}
                  organization={
                    organizations.get(notice.seat.organization) ??
                    notice.seat.organization
                  }
                  bots={ownBots}
                  addAccount={openAccounts}
                  done={() => {
                    seatsRead.refresh();
                    dispatchEvent(new Event(SEATS_CHANGED));
                    // The count beside the menu is read again with it.
                    dispatchEvent(new Event(TASK_CHANGED));
                  }}
                />
              )}
              {"skills" in notice && seatSkills && (
                <SkillsProvider env={skillsEnv}>
                  <SeatSkills
                    key={noticeKey(notice)}
                    port={seatSkills}
                    org={notice.skills.organization}
                    seat={notice.skills.id}
                    bot={botAt(notice.skills)}
                    done={() => {
                      seatsRead.refresh();
                      dispatchEvent(new Event(SEATS_CHANGED));
                      // The count beside the menu is read again with
                      // it.
                      dispatchEvent(new Event(TASK_CHANGED));
                    }}
                  />
                </SkillsProvider>
              )}
              {"answer" in notice && <Answer last={notice.answer.last} />}
              {"cowork" in notice && (
                <>
                  <h1 className="screen-title wrap-anywhere">
                    {notice.cowork.title || t("inbox.untitled")}
                  </h1>
                  {openCowork && notice.cowork.page && (
                    <Button
                      variant="outline"
                      size="sm"
                      className="self-start"
                      onClick={() => {
                        if (notice.cowork.thread) openConversation(notice);
                        else
                          openCowork(
                            notice.cowork.org ?? "",
                            notice.cowork.page ?? "",
                          );
                      }}
                    >
                      {t("inbox.openInCowork")}
                    </Button>
                  )}
                  {notice.cowork.share && (
                    <p className="text-sm text-muted-foreground">
                      {t("inbox.sharedElsewhere")}
                    </p>
                  )}
                  {unopened && (
                    <p role="alert" className="text-xs text-danger">
                      {unopened}
                    </p>
                  )}
                </>
              )}
              {"answer" in notice && openChat && (
                <ChatRow
                  name={names(notice.answer.with)}
                  open={() =>
                    openChat(notice.answer.with, notice.answer.last.id)
                  }
                />
              )}
              {"answer" in notice && (
                <p className="text-xs text-muted-foreground">
                  {t("inbox.pointsThere")}
                </p>
              )}
            </InboxReading>
          </div>
        ) : nothing ? null : (
          <InboxChoose
            line={t(shown === "tasks" ? "inbox.chooseTask" : "inbox.choose")}
          />
        )}
      </section>
    </div>
  );
}

// A new message: whom it goes to, chosen among this PC's bots, and what
// it says. It lands in their Inbox and wakes nobody.
function NewMessage({
  bots,
  counterpart,
  send,
}: {
  bots: readonly Participant[];
  counterpart: (id: string) => Counterpart;
  send: (to: string, body: string) => Promise<void>;
}) {
  const t = useT();
  const [to, setTo] = useHeld<string | undefined>(NEW_RECIPIENT, undefined);
  const chosen = to === undefined ? undefined : counterpart(to);
  return (
    <div className="flex max-w-2xl flex-col gap-4 overflow-y-auto px-7 py-7">
      <h1 className="screen-title">{t("inbox.newMessage")}</h1>
      <fieldset className="flex flex-col gap-1">
        <legend className="mb-1 text-sm font-semibold">{t("inbox.to")}</legend>
        {bots.length === 0 && (
          <p className="text-sm text-muted-foreground">{t("inbox.noOneTo")}</p>
        )}
        {bots.map((bot) => {
          const one = counterpart(bot.id);
          return (
            <button
              key={bot.id}
              type="button"
              aria-pressed={to === bot.id}
              onClick={() => setTo(bot.id)}
              className="flex items-center gap-2.5 rounded-lg p-2 text-left hover:bg-muted/60 aria-pressed:bg-primary/10"
            >
              <HubAvatar id={bot.id} size={28} />
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="truncate text-sm font-semibold">
                  {one.name}
                </span>
                <span className="truncate text-xs text-muted-foreground">
                  {one.who}
                </span>
              </span>
            </button>
          );
        })}
      </fieldset>
      <Compose
        about={NEW_MESSAGE}
        label={
          chosen
            ? t("inbox.messageTo", { name: chosen.name })
            : t("inbox.pickSomeone")
        }
        disabled={!chosen}
        // Once sent, whom it went to is chosen no longer, so the next
        // message does not go there unasked.
        send={(body) =>
          to
            ? send(to, body).then(() =>
                setTo((now) => (now === to ? undefined : now)),
              )
            : Promise.resolve()
        }
      />
      <p className="text-xs text-muted-foreground">
        {t("inbox.landsEvenOff")}{" "}
        {chosen?.bot && t("inbox.botReadsLater", { name: chosen.name })}
      </p>
    </div>
  );
}

// When a letter was sent, to the minute, as the web says it.
const toMinute: Intl.DateTimeFormatOptions = {
  year: "numeric",
  month: "short",
  day: "numeric",
  hour: "2-digit",
  minute: "2-digit",
};

// An organization's mail to every member: what it said.
function OrgMailRead({ mail }: { mail: OrgMail }) {
  const format = useFormat();
  return (
    <InboxLetter
      subject={mail.subject}
      when={format.dateTime(mail.sentAt, toMinute)}
    >
      <Markdown text={mail.body} />
    </InboxLetter>
  );
}

// A bot's answer in Chat: what it said. A notification is answered
// where it happened.
function Answer({ last }: { last: Sent }) {
  const format = useFormat();
  return (
    <InboxLetter when={format.dateTime(last.sentAt, toMinute)}>
      <Markdown text={last.body} />
    </InboxLetter>
  );
}
