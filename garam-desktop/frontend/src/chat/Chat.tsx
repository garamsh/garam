import { EmptyPane } from "@garam/design/components/empty-pane";
import { useHanded } from "@garam/design/hooks/use-handed";
import { type ChatState, useChatManage } from "./chatManage";
import { Button } from "@garam/design/ui/button";
import { useHeld } from "@garam/design/hooks/use-held";
import { chatDraft } from "./drafts";
import {
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import { EngineInstall } from "../auth/EngineInstall";
import type { CoworkCore } from "../core/coworkCore";
import { useT } from "../i18n";
import { type ChatRow, ChatList } from "./ChatList";
import { ChatPanel, type PanelView } from "./ChatPanel";
import type { Whose } from "./ChatWhose";
import { declaredAI, useAIWords } from "../bots/botAI";
import { whyAway } from "../bots/placedState";
import { ModelSetting } from "./ModelSetting";
import { Conversation } from "./Conversation";
import { ADDS, useAccounts } from "../auth/accounts";
import { modelKey } from "../bots/botModels";
import {
  type ChatBot,
  type HubCore,
  Kind,
  OWNER,
  type Participant,
  type Secret,
  type Sent,
} from "../core/hub";
import { MessagesLoading } from "../components/Loading";
import { saysUnreached } from "../core/unreached";
import { message } from "../lib/message";
import { NewChat } from "./NewChat";
import { filled, useKept, useOrgsAlone } from "../orgs/orgAlone";
import {
  botChats,
  latestChat,
  ORG_REFRESH_MS,
  type OrgChats,
} from "../core/orgChats";
import { useOrgPresence } from "../orgs/orgPresence";
import { OrgUnread } from "../inbox/OrgFilter";
import { unreadOrg } from "../core/orgReads";
import {
  type Core,
  ListingState,
  LoginState,
  type OpenedChat,
  SignInKind,
} from "../core/place";
import { PlaceStateContext } from "../computer/PlaceState";
import { atWork, limitEnds, stateOf } from "../bots/state";
import { answeredInTime } from "../core/tasks";
import { showingChat } from "./shownChat";
import { useWorks } from "./works";
import { usePolled } from "../lib/usePolled";

// What the chat screen asks of the core besides the hub: which bots
// work, where each runs and on which engine, and whether this PC's
// bots are signed in to Claude.
export type ChatCore = HubCore &
  Pick<
    Core,
    | "listBots"
    | "readBot"
    | "engines"
    | "secrets"
    | "setModel"
    | "login"
    | "daemonStatus"
    | "presence"
  >;

// The chats of the owner, one with each bot it runs, and the one
// opened: a person, or a bot another runs, gets a message in the
// Inbox. opened is a chat to open at its message, as a clicked
// notification asks, a new object each click. profile draws the
// profile of the bot a chat is with beside it (ADR-0365): this PC's by
// its name, a cluster's by itself. finding shows the dialog a chat is
// started from.
// What one organization answered when asked for its clusters' bots.
type Answer = { bots: ChatBot[] } | { error: unknown };
type Placed = ChatBot & { organization: string };
const NONE: readonly { id: string; name: string }[] = [];
// How long a chat of this PC waits to be opened by itself for the
// organizations to say whether theirs is later.
const ORG_WAIT_MS = 1_000;
const STATUSES = ["online", "away", "offline", "working"] as const;

// The chats are every one of the person's (ADR-0398): the bots this PC
// runs, and the bots each organization placed on its clusters that the
// person may chat with (ADR-0303), each named by the place it runs on
// as the console names it. Each organization is drawn as it answers: one
// that does not is named with a way to ask it again, and holds nothing
// else back.
export function Chat({
  core,
  opened,
  profile,
  newBot,
  signInToClaude,
  finding,
  setFinding,
  organizations = NONE,
  cowork,
  account,
  openCowork,
  openLink,
  toldUnreached = false,
}: {
  core: ChatCore;
  // The Cowork a task made from a message goes to; without tasks in it,
  // none is made.
  cowork?: CoworkCore;
  // Who is signed in.
  account?: string;
  openCowork?: (space: string, page: string, comment?: string) => void;
  openLink?: (url: string) => void;
  // A notice on the window already says a server was not reached.
  toldUnreached?: boolean;
  // The organizations joined.
  organizations?: readonly { id: string; name: string }[];
  opened?: OpenedChat;
  profile: (
    bot: { id: string; cluster?: ChatBot },
    close: () => void,
    quote: (words: string) => void,
  ) => ReactNode;
  // Asks for the card a bot is made with.
  newBot: () => void;
  // Opens where this PC's bots are signed in to Claude.
  signInToClaude: () => void;
  finding: boolean;
  setFinding: (finding: boolean) => void;
}) {
  const t = useT();
  // Absent until the core answers.
  const [all, setAll] = useState<Participant[]>();
  const [failure, setFailure] = useState<string>();
  // The open bot's model is one its key refuses.
  const [lacking, setLacking] = useState(false);
  const [open, setOpen] = useHanded<Participant>("chat.open");
  // A chat on the screen is not told of in a toast.
  useEffect(() => {
    showingChat(open?.id);
    return () => showingChat(undefined);
  }, [open?.id]);
  // The message of the open chat a click asked to show.
  const [shown, setShown] = useState<OpenedChat>();
  // The participant a click named whom the hub does not hold.
  const [missing, setMissing] = useState<string>();
  // What the panel beside the chat shows, while it is open.
  const [panel, setPanel] = useHanded<PanelView>("chat.panel");
  // Another chat finds an open panel at its first view.
  const [panelOf, setPanelOf] = useState(open?.id);
  if (panelOf !== open?.id) {
    setPanelOf(open?.id);
    if (panel) setPanel({ view: "chat" });
  }
  // The message being written to the open bot, held through the chat
  // being left and come back to.
  const [draft, setDraft] = useHeld(chatDraft(open?.id), "");
  // The opened last acted on, so a later read of the participants
  // does not open it again.
  const acted = useRef<OpenedChat>(undefined);
  const works = useWorks(core);
  // Counts the chats asked for by name, for the list to show its row.
  const [asks, setAsks] = useState(0);

  const words = useAIWords(core);
  // Where each bot runs, once the core says.
  const [where, setWhere] = useState<ReadonlyMap<string, string>>(new Map());
  // The engines whose bots use this PC's login, once the core says.
  const [signsHere, setSignsHere] = useState<ReadonlySet<string>>(new Set());
  const listing = usePolled(core.listBots);
  const chatsRead = usePolled(
    useCallback(() => core.conversations(OWNER), [core]),
  );

  const read = useCallback(() => {
    setFailure(undefined);
    core.participants().then(setAll, (error) => setFailure(message(error)));
  }, [core]);
  useEffect(read, [read]);
  // What each organization answered, by its id; none while it is asked.
  const [answers, setAnswers] = useState<ReadonlyMap<string, Answer>>(
    new Map(),
  );
  // The latest ask of each organization, whose answer alone is kept.
  const turns = useRef(new Map<string, number>());
  const readCluster = useCallback(
    (id: string) => {
      const turn = (turns.current.get(id) ?? 0) + 1;
      turns.current.set(id, turn);
      const answer = (next?: Answer) =>
        turns.current.get(id) === turn &&
        setAnswers((was) => {
          const now = new Map(was);
          if (next) now.set(id, next);
          else now.delete(id);
          return now;
        });
      answer();
      answeredInTime(core.chatBots(id)).then(
        (bots) => answer({ bots }),
        (error: unknown) => answer({ error }),
      );
    },
    [core],
  );
  // Which organizations are asked, so a later read of the same ones
  // asks nothing again.
  const asked = organizations.map((one) => one.id).join(" ");
  useEffect(() => {
    for (const id of asked ? asked.split(" ") : []) readCluster(id);
  }, [asked, readCluster]);
  const pending = organizations.some((one) => !answers.has(one.id));
  const placedBots = useMemo(
    () =>
      (asked ? asked.split(" ") : []).flatMap((id) => {
        const one = answers.get(id);
        return one && "bots" in one
          ? one.bots.map((bot) => ({ ...bot, organization: id }))
          : [];
      }),
    [asked, answers],
  );
  const failed = organizations.flatMap((one) => {
    const answer = answers.get(one.id);
    return answer && "error" in answer
      ? [{ ...one, reason: message(answer.error, t) }]
      : [];
  });
  // Every cluster's bot answered so far.
  const seen = useRef(new Map<string, Placed>());
  // A cluster's bot by its grn, which is the id it is chatted with by.
  // The open one keeps what was last answered of it while its
  // organization is not answering, so its chat stays in that space.
  const onCluster = useMemo(() => {
    for (const one of placedBots) seen.current.set(one.grn, one);
    const now = new Map(placedBots.map((one) => [one.grn, one] as const));
    const kept = open && seen.current.get(open.id);
    if (kept) now.set(kept.grn, kept);
    return now;
  }, [placedBots, open]);
  // Everyone the owner can chat with: the bots it runs, on this PC or
  // a cluster that has answered.
  const bots = useMemo(
    () =>
      all && [
        ...all.filter((one) => one.kind === "bot"),
        ...placedBots.map((one): Participant => ({
          id: one.grn,
          kind: Kind.KindBot,
          name: one.name,
          role: "",
          look: "",
        })),
      ],
    [all, placedBots],
  );
  // What the core could not say about where the bots run or which
  // engines there are, on which signing in to Claude hangs.
  const [whereFailure, setWhereFailure] = useState<string>();
  const [enginesFailure, setEnginesFailure] = useState<string>();
  useEffect(() => {
    if (!bots) return;
    let current = true;
    void Promise.allSettled(
      // A cluster's bot is no bot of this PC: its place is its own.
      bots
        .filter((bot) => !onCluster.has(bot.id))
        .map(async (bot) => {
          const read = await core.readBot(bot.id);
          const { runtime } = read.settings.environment;
          return [
            bot.id,
            runtime
              ? t("place.named", {
                  place: t("place.personalPc"),
                  name: runtime,
                })
              : t("place.personalPc"),
          ] as const;
        }),
    ).then((results) => {
      if (!current) return;
      setWhere(
        new Map([
          ...results.flatMap((one) =>
            one.status === "fulfilled" ? [one.value] : [],
          ),
          ...[...onCluster.values()].map(
            (one) =>
              [
                one.grn,
                // By its name, which says which of them it is.
                one.instanceName,
              ] as const,
          ),
        ]),
      );
      const failed = results.find((one) => one.status === "rejected");
      setWhereFailure(failed && message(failed.reason));
    });
    return () => {
      current = false;
    };
  }, [core, bots, onCluster, t]);
  useEffect(() => {
    core.engines().then(
      (list) => {
        setSignsHere(
          new Set(
            list
              .filter((one) => one.signIn.kind === SignInKind.SignInPlace)
              .map((one) => one.id),
          ),
        );
        setEnginesFailure(undefined);
      },
      (error) => setEnginesFailure(message(error)),
    );
  }, [core]);
  // Whether this PC has no Claude Code, one too old for the place's
  // logins, or no Claude login at a daemon that does not name the bots
  // that wait for one. The last two come with the owner's secrets, since a
  // bot given a model key needs no login. A later read
  // takes the place of one still on its way.
  const place = useContext(PlaceStateContext);
  const [noClaude, setNoClaude] = useState<
    "install" | { keys: Secret[]; old: boolean }
  >();
  const claudeReads = useRef(0);
  const claudeFollows = useRef(false);
  const readClaude = useCallback(async () => {
    const at = ++claudeReads.current;
    const read = async () => {
      const { state, login, waitingNamed } = await core.login();
      if (at === claudeReads.current) claudeFollows.current = !!waitingNamed;
      if (login?.state === "notInstalled") return "install";
      const out =
        !waitingNamed &&
        (login?.state === "missing" || login?.state === "expired");
      const old = login?.state === "unsupported";
      if (state !== LoginState.LoginNone && !out && !old) return undefined;
      return { keys: await core.secrets().catch(() => []), old };
    };
    const found = await read().catch(() => undefined);
    if (at !== claudeReads.current) return;
    if (found) claudeFollows.current = true;
    setNoClaude(found);
  }, [core]);
  // Read again as a chat opens and as the service comes and goes.
  useEffect(() => void readClaude(), [readClaude, place, open?.id]);
  // And with the accounts, which a sign-in changes. A daemon that does
  // not name the bots that wait runs Claude Code for each read, so it is
  // asked this often only while the chat says something of its answer.
  const accounts = useAccounts().engines[ADDS]?.answer;
  useEffect(() => {
    if (claudeFollows.current) void readClaude();
  }, [readClaude, accounts]);
  // Whether the service says the host sandbox, which gives a bot its
  // workspace, is not ready (ADR-0361); read as the Claude login is.
  const [noSandbox, setNoSandbox] = useState(false);
  useEffect(() => {
    core.daemonStatus().then(
      (answer) =>
        setNoSandbox(
          answer.state === ListingState.ListingRead &&
            (answer.status.providers ?? []).some(
              (one) => one.name === "host-sandbox" && !one.ready,
            ),
        ),
      () => setNoSandbox(false),
    );
  }, [core, place, open?.id]);
  // The latest message of each chat, which the list shows and orders
  // by.
  const last = useMemo(
    () =>
      new Map<string, Sent>(
        (chatsRead.data ?? []).map((one) => [one.with, one.last] as const),
      ),
    [chatsRead.data],
  );
  const unread = useMemo(
    () =>
      new Map(
        (chatsRead.data ?? []).map((one) => [one.with, one.unread] as const),
      ),
    [chatsRead.data],
  );
  // The chats kept by the platform, of every organization in one read;
  // one it could not read is asked again by itself (ADR-0398).
  // Which organizations an answer was read for goes with it.
  const readOrgChats = useCallback(
    async (): Promise<OrgChats & { asked: string }> => ({
      ...(asked
        ? await answeredInTime(core.orgChats(asked.split(" ")))
        : { chats: [], orgs: [] }),
      asked,
    }),
    [core, asked],
  );
  const orgChats = usePolled(readOrgChats, ORG_REFRESH_MS);
  const readOne = useCallback(
    (org: string) => answeredInTime(core.chatsOfOrg(org)),
    [core],
  );
  const alone = useOrgsAlone(readOne, ORG_REFRESH_MS);
  useKept(alone.keep, orgChats.data?.orgs ?? []);
  const placedChats = useMemo(
    () =>
      botChats(
        alone.parts.reduce<OrgChats | undefined>(
          (all, part) => filled(all, [part], "chats", latestChat),
          orgChats.data,
        ),
      ),
    [orgChats.data, alone.parts],
  );
  const orgsUnread = (orgChats.data?.orgs ?? []).filter(
    (one) =>
      unreadOrg(one) &&
      !alone.parts.some((part) =>
        part.orgs?.some((o) => o.org === one.org && !unreadOrg(o)),
      ),
  );
  // What the person set on each chat, and its latest message.
  const chatStates = useMemo(
    () =>
      new Map<string, ChatState>([
        ...(chatsRead.data ?? []).map(
          (one) =>
            [
              one.with,
              { name: one.name, archived: one.archived, lastId: one.last.id },
            ] as const,
        ),
        ...placedChats.map((one) => [one.with, one] as const),
      ]),
    [chatsRead.data, placedChats],
  );
  // Nothing of a chat just archived or deleted stays on screen, and the
  // chat that then shows was chosen by nobody.
  const dropped = useRef(false);
  const {
    shown: states,
    deleted,
    manage,
  } = useChatManage({
    core,
    chats: chatStates,
    changed: () => {
      chatsRead.refresh();
      orgChats.refresh();
      alone.refresh();
    },
    closed: (ids) => {
      if (!open || !ids.includes(open.id)) return;
      dropped.current = true;
      setOpen(undefined);
      setPanel(undefined);
    },
  });
  // When each chat was last said, the latest first: this PC's and the
  // organizations' in one order.
  const recent = useMemo(() => {
    const at = [...last].map(
      ([id, sent]) => [id, sent.sentAt as string] as const,
    );
    for (const one of placedChats)
      if (one.lastId) at.push([one.with, one.lastAt as string]);
    return new Map(at.sort((a, b) => Date.parse(b[1]) - Date.parse(a[1])));
  }, [last, placedChats]);
  // An archived chat counts for nothing until a message brings it back.
  const allUnread = useMemo(
    () =>
      new Map(
        [
          ...unread,
          ...placedChats.map((one) => [one.with, one.unread] as const),
        ].filter(([id]) => !states.get(id)?.archived),
      ),
    [unread, placedChats, states],
  );
  const presence = useOrgPresence(core, asked, ORG_REFRESH_MS);
  // The bots deleted whose chats stay: this PC's the place no longer
  // lists, and a cluster's as garam says it. A bot with no chat is left
  // alone, as one just made is listed only at the next read.
  const goneBots = useMemo(() => {
    const here = new Set(listing.data?.bots?.map((bot) => bot.name));
    const listed =
      !listing.failure && listing.data?.state === ListingState.ListingRead;
    return new Set([
      ...(listed
        ? (all ?? [])
            .filter(
              (one) =>
                one.kind === "bot" && !here.has(one.id) && recent.has(one.id),
            )
            .map((one) => one.id)
        : []),
      ...placedChats.filter((one) => one.gone).map((one) => one.with),
    ]);
  }, [all, listing.data, listing.failure, placedChats, recent]);
  // A chat is shown under the name the person gave it, or its bot's.
  const asShown = useCallback(
    (one: Participant): Participant => {
      const name = states.get(one.id)?.name;
      return name ? { ...one, name } : one;
    },
    [states],
  );
  const [chats, archived] = useMemo(() => {
    const had = [...recent.keys()]
      .filter((id) => !deleted.has(id))
      .map((id): Participant | undefined => {
        const one = bots?.find((each) => each.id === id);
        const state = states.get(id);
        // No organization lists a deleted bot, whose chat stays.
        if (one || !state?.gone) return one;
        return {
          id,
          kind: Kind.KindBot,
          name: state.withName || t("chat.gone"),
          role: "",
          look: "",
        };
      })
      .filter((one) => one !== undefined);
    const every =
      open && !had.some((one) => one.id === open.id) ? [open, ...had] : had;
    return [
      every.filter((one) => !states.get(one.id)?.archived).map(asShown),
      every.filter((one) => states.get(one.id)?.archived).map(asShown),
    ];
  }, [recent, bots, open, states, deleted, asShown, t]);
  const working = useMemo(
    () => new Set(listing.data?.bots?.filter(atWork).map((bot) => bot.name)),
    [listing.data],
  );
  // Whether the last read of the place says which bots work.
  const placeRead =
    !listing.failure && listing.data?.state === ListingState.ListingRead;
  // Whose each cluster's bot was last known to be, kept while its
  // organization is asked again or does not answer.
  const whose = useRef(new Map<string, Whose>());
  const rows = useMemo(() => {
    const chatOf = new Map(placedChats.map((one) => [one.with, one] as const));
    const here = new Map(
      (listing.data?.bots ?? []).map((one) => [one.name, one] as const),
    );
    const every = bots ?? [];
    // The open chat has its row while its bot's organization is silent.
    const shownToo =
      open && !every.some((one) => one.id === open.id) ? [open] : [];
    return new Map(
      [...every, ...shownToo, ...chats, ...archived].map(
        (one): [string, ChatRow] => {
          const about = {
            own:
              every.find((each) => each.id === one.id)?.name ??
              states.get(one.id)?.withName,
            named: states.get(one.id)?.name,
            gone: goneBots.has(one.id),
          };
          const at = recent.get(one.id);
          const placed = onCluster.get(one.id);
          if (placed) {
            const chat = chatOf.get(one.id);
            // A bot an organization that was read says nothing of is off.
            const standing = presence.get(placed.organization);
            const said = standing?.get(one.id);
            const was = whose.current.get(one.id);
            const known: Whose = {
              org:
                organizations.find((o) => o.id === placed.organization) ??
                was?.org,
              teams: chat ? (chat.teams ?? []) : (was?.teams ?? []),
              moreTeams: chat ? chat.moreTeams : was?.moreTeams,
            };
            whose.current.set(one.id, known);
            return [
              one.id,
              {
                ...about,
                ...known,
                at,
                status:
                  standing &&
                  (STATUSES.find((s) => s === standing.get(one.id)?.status) ??
                    "offline"),
                statusLabel: said && whyAway(t, said),
              },
            ];
          }
          const bot = here.get(one.id);
          const kind = bot && placeRead ? stateOf(bot, t, String).kind : "";
          return [
            one.id,
            {
              ...about,
              at,
              status:
                !kind || kind === "unreported"
                  ? undefined
                  : // A bot that pauses after its task still works on it.
                    kind === "working" || kind === "pausing"
                    ? "working"
                    : kind === "ready"
                      ? "online"
                      : "offline",
            },
          ];
        },
      ),
    );
  }, [
    bots,
    recent,
    onCluster,
    placedChats,
    presence,
    organizations,
    listing.data,
    placeRead,
    t,
    open,
    chats,
    archived,
    states,
    goneBots,
  ]);
  // Long enough for the organizations to answer where they are going
  // to at once; a chat of this PC is not kept waiting for longer.
  const [waited, setWaited] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setWaited(true), ORG_WAIT_MS);
    return () => clearTimeout(timer);
  }, []);
  // The chat opened before the organizations answered: nobody chose it,
  // so it is not marked read until the owner does or writes to it.
  const [unchosen, setUnchosen] = useState<string>();
  // With nothing named, the latest chat shows, or the first bot where
  // there is none yet.
  useEffect(() => {
    if (open || opened || !bots || !chatsRead.data) return;
    // Which chat is the latest is not known until the organizations'
    // were answered or could not be, and one shown is marked read.
    const early = orgChats.data?.asked !== asked && !orgChats.failure;
    if (early && !(waited && last.size > 0)) return;
    // The latest chat may be with a bot still to be answered for.
    const latest = recent.keys().next().value;
    if (latest && pending && !bots.some((one) => one.id === latest)) return;
    const first =
      chats[0] ??
      (dropped.current
        ? undefined
        : bots.find((one) => !states.get(one.id)?.archived));
    if (first) {
      setOpen(first);
      setUnchosen(early || dropped.current ? first.id : undefined);
    }
  }, [
    open,
    opened,
    bots,
    chatsRead.data,
    recent,
    chats,
    pending,
    asked,
    orgChats.data,
    orgChats.failure,
    waited,
    last,
    states,
  ]);
  useEffect(() => {
    if (!opened || !bots || acted.current === opened) return;
    const other = bots.find((one) => one.id === opened.participant);
    if (!other && pending) return;
    acted.current = opened;
    setUnchosen(undefined);
    setOpen(other);
    setShown(other && opened);
    setAsks((n) => n + 1);
    setMissing(other ? undefined : opened.participant);
    if (other && opened.work) atWorkOf(other.id, opened.work);
  }, [opened, bots, pending]);
  // Opens the panel of the chat with bot at one of its works, which the
  // chat's opening would otherwise set back to its first view.
  const atWorkOf = (bot: string, id: string) => {
    setPanelOf(bot);
    setPanel({ view: "work", id });
  };
  // Opens one as the owner chooses, with no message a click named.
  const choose = (one: Participant) => {
    setShown(undefined);
    setMissing(undefined);
    setUnchosen(undefined);
    setOpen(one);
    setAsks((n) => n + 1);
    setFinding(false);
  };

  // What a bot runs on, in words: as garam answers it for one on a
  // cluster, and as the place lists it for one of this PC, of which
  // nothing is said until it has.
  const aiOf = (one: Participant) => {
    if (one.kind !== "bot") return undefined;
    const placed = onCluster.get(one.id);
    if (placed) return words(placed.ai);
    if (!listing.data) return undefined;
    const bot = listing.data.bots?.find((each) => each.name === one.id);
    const said = words(bot && declaredAI(bot));
    if (!bot) return said;
    return (
      <ModelSetting
        key={bot.name}
        core={core}
        bot={bot}
        called={one.name}
        now={Date.now()}
        changed={listing.refresh}
        said={said}
        lacks={setLacking}
      />
    );
  };

  const pane = () => {
    if (open) {
      // A bot on a cluster: this PC neither runs it nor knows its task,
      // its settings, and its chat carries no files.
      const placed = onCluster.has(open.id);
      const engine = open.harness || ADDS;
      const claude =
        open.kind === "bot" && !placed && signsHere.has(engine)
          ? noClaude
          : undefined;
      // An old Claude Code holds up the bots on this PC's logins alone. A
      // daemon that says which account is in use names those bots.
      const listed = accounts?.accounts ?? [];
      const onLogin =
        !listed.some((each) => each.inUse) ||
        listed.some((each) => each.bots?.includes(open.id));
      return (
        <Conversation
          key={open.id}
          core={core}
          other={asShown(open)}
          gone={goneBots.has(open.id)}
          shown={shown}
          // Unknown where the place did not answer.
          working={
            open.kind !== "bot" || !placeRead || placed
              ? undefined
              : working.has(open.id)
          }
          files={!placed}
          cluster={placed}
          limitEnds={
            placed
              ? undefined
              : limitEnds(
                  listing.data?.bots?.find((each) => each.name === open.id)
                    ?.available,
                )
          }
          draft={draft}
          setDraft={setDraft}
          row={rows.get(open.id)}
          ai={aiOf(open)}
          blocked={lacking}
          changeKey={
            open.kind === "bot" && !goneBots.has(open.id)
              ? () => setPanel({ view: "bot" })
              : undefined
          }
          togglePanel={
            open.kind === "bot" && !goneBots.has(open.id)
              ? () => setPanel(panel ? undefined : { view: "chat" })
              : undefined
          }
          panelOpen={panel !== undefined}
          viewed={panel?.view === "work" ? panel.id : undefined}
          step={panel?.view === "work" ? panel.step : undefined}
          openWork={
            open.kind === "bot" && !goneBots.has(open.id)
              ? (id, step) => setPanel({ view: "work", id, step })
              : undefined
          }
          profile={
            open.kind === "bot" && !goneBots.has(open.id)
              ? () =>
                  setPanel(panel?.view === "bot" ? undefined : { view: "bot" })
              : undefined
          }
          profiled={panel?.view === "bot"}
          panel={
            open.kind === "bot" && panel
              ? (said, record) => (
                  <ChatPanel
                    bot={open}
                    view={panel}
                    show={setPanel}
                    close={() => setPanel(undefined)}
                    said={said}
                    record={record}
                    earlier={
                      onCluster.has(open.id)
                        ? (token) => core.earlierChat(open.id, token)
                        : undefined
                    }
                    file={core.messageFile}
                    cowork={cowork}
                    space={onCluster.get(open.id)?.organization ?? ""}
                    openCowork={openCowork}
                    profile={(close) =>
                      profile(
                        { id: open.id, cluster: onCluster.get(open.id) },
                        close,
                        (words) =>
                          setDraft(
                            (now) => `${now ? `${now}\n` : ""}> ${words}\n\n`,
                          ),
                      )
                    }
                  />
                )
              : undefined
          }
          unchosen={open.id === unchosen}
          onWrote={() => setUnchosen(undefined)}
          sent={() => {
            chatsRead.refresh();
            orgChats.refresh();
            alone.refresh();
            works.refresh();
          }}
          tasks={
            cowork?.tasks &&
            openLink && {
              cowork,
              calls: cowork.tasks,
              // The chat's own, whatever organization is chosen: a bot
              // of this PC is the person's, a cluster's its
              // organization's.
              space: onCluster.get(open.id)?.organization ?? "",
              account,
              openCowork,
              openLink,
            }
          }
          signIn={
            claude === "install"
              ? "none"
              : claude && !modelKey(engine, claude.keys, open.id)
                ? claude.old
                  ? onLogin
                    ? "update"
                    : undefined
                  : signInToClaude
                : undefined
          }
          notice={
            placed ? undefined : open.kind === "bot" && noSandbox ? (
              <p
                role="status"
                className="rounded-lg border bg-muted/50 py-2 px-3 text-sm"
              >
                {t("chat.noSandbox", { name: open.name })}
              </p>
            ) : (
              claude === "install" && (
                <div className="rounded-lg border bg-muted/50 py-2 pr-2 pl-3">
                  <EngineInstall
                    openLink={openLink}
                    about={t("chat.noClaudeCode", { name: open.name })}
                    onCheck={readClaude}
                  />
                </div>
              )
            )
          }
        />
      );
    }
    // With nothing open, a chat may still be with a bot to be answered
    // for.
    if (!failure && (!bots || pending)) {
      return (
        <div className="mx-auto w-full max-w-3xl px-7 py-7">
          <MessagesLoading />
        </div>
      );
    }
    // Where an organization did not answer, whether there is a bot is
    // not known.
    if (bots?.length === 0 && failed.length === 0) {
      return (
        <EmptyPane
          heading
          line={t("chat.noneTitle")}
          action={{ label: t("chat.newBot"), run: newBot }}
        />
      );
    }
    return null;
  };
  // A server not reached fails every read at once, so their lines are
  // one, with one retry that asks them all again.
  const lost = (reason?: string) => !!reason && saysUnreached(reason, t);
  const unreached = [
    ...new Set(
      [
        whereFailure,
        enginesFailure,
        listing.failure,
        chatsRead.failure,
        ...failed.map((one) => one.reason),
        orgChats.failure,
        failure,
      ].filter((reason) => lost(reason)),
    ),
  ];
  const readAgain = () => {
    read();
    listing.refresh();
    chatsRead.refresh();
    orgChats.refresh();
    for (const one of failed) {
      readCluster(one.id);
      alone.retry(one.id);
    }
  };
  return (
    <>
      <ChatList
        chats={chats}
        archived={archived}
        everyone={[...(bots ?? []), ...chats, ...archived]
          .filter(
            (one, at, all) =>
              all.findIndex((other) => other.id === one.id) === at,
          )
          .map(asShown)}
        manage={manage}
        unread={allUnread}
        rows={rows}
        works={works.data}
        openWork={(one, id) => {
          choose(one);
          atWorkOf(one.id, id);
        }}
        open={open?.id}
        asks={asks}
        choose={choose}
        reading={
          !failure &&
          (!bots || !chatsRead.data || (bots.length === 0 && pending))
        }
      />
      {finding && (
        <NewChat
          everyone={(bots ?? [])
            .filter((one) => !goneBots.has(one.id))
            .map(asShown)}
          where={where}
          close={() => setFinding(false)}
          choose={choose}
        />
      )}
      <div className="flex min-h-0 min-w-0 flex-1">
        <div className="flex min-h-0 min-w-0 flex-1 flex-col">
          {missing && (
            <p role="alert" className="px-7 pt-3 text-xs text-danger">
              {t("chat.missing", { name: missing })}
            </p>
          )}
          {unreached.length > 0 && (
            <div className="flex items-center gap-2 px-7 pt-3">
              {!toldUnreached &&
                unreached.map((reason) => (
                  <p key={reason} role="alert" className="text-xs text-danger">
                    {reason}
                  </p>
                ))}
              <Button variant="outline" size="sm" onClick={readAgain}>
                {t("chat.tryAgain")}
              </Button>
            </div>
          )}
          {[
            whereFailure &&
              !lost(whereFailure) &&
              t("chat.whereFailed", { reason: whereFailure }),
            enginesFailure &&
              !lost(enginesFailure) &&
              t("chat.enginesFailed", { reason: enginesFailure }),
            listing.failure &&
              !lost(listing.failure) &&
              t("chat.workingFailed", { reason: listing.failure }),
            chatsRead.failure &&
              !lost(chatsRead.failure) &&
              t("chat.chatsFailed", { reason: chatsRead.failure }),
          ]
            .filter((line): line is string => !!line)
            .map((line) => (
              <p
                key={line}
                role="alert"
                className="px-7 pt-3 text-xs text-danger"
              >
                {line}
              </p>
            ))}
          {failed
            .filter((one) => !lost(one.reason))
            .map((one) => (
              <div key={one.id} className="flex items-center gap-2 px-7 pt-3">
                <p role="alert" className="text-xs text-danger">
                  {t("chat.clusterFailed", {
                    organization: one.name,
                    reason: one.reason,
                  })}
                </p>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => {
                    readCluster(one.id);
                    if (orgsUnread.some((unread) => unread.org === one.id))
                      alone.retry(one.id);
                  }}
                >
                  {t("chat.tryAgain")}
                </Button>
              </div>
            ))}
          {orgChats.failure && !lost(orgChats.failure) && (
            <div className="flex items-center gap-2 px-7 pt-3">
              <p role="alert" className="text-xs text-danger">
                {t("chat.chatsFailed", { reason: orgChats.failure })}
              </p>
              <Button variant="outline" size="sm" onClick={orgChats.refresh}>
                {t("chat.tryAgain")}
              </Button>
            </div>
          )}
          {orgsUnread
            .filter((one) => !failed.some((each) => each.id === one.org))
            .map((one) => (
              <div key={one.org} className="px-7 pt-3">
                <OrgUnread
                  name={
                    organizations.find((o) => o.id === one.org)?.name ??
                    one.name
                  }
                  retry={() => alone.retry(one.org)}
                />
              </div>
            ))}
          {failure && !lost(failure) && (
            <div className="flex flex-col items-start gap-2 px-7 pt-3">
              <p role="alert" className="text-xs text-danger">
                {t("chat.hereFailed", { reason: failure })}
              </p>
              <Button variant="outline" onClick={read}>
                {t("chat.tryAgain")}
              </Button>
            </div>
          )}
          {pane()}
        </div>
      </div>
    </>
  );
}
