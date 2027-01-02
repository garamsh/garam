import { useHanded } from "@garam/design/hooks/use-handed";
import { Toaster } from "@garam/design/ui/toast";
import { KeptNotices } from "./chat/KeptNotices";
import { saysUnreached } from "./core/unreached";
import { MENU_ICONS } from "@garam/design/menu/space-menu";
import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { ConfirmDialog } from "@garam/design/settings/closing";
import { hasUnsaved } from "@garam/design/settings/unsaved";
import {
  CalendarIcon,
  SquareCheckBigIcon,
  FilePlusIcon,
  HouseIcon,
  FileTextIcon,
  MessagesSquareIcon,
  MoreHorizontalIcon,
  PenToolIcon,
  PlusIcon,
  SettingsIcon,
  Trash2Icon,
  FolderIcon,
  BotIcon,
  StoreIcon,
  UserIcon,
  ZapIcon,
} from "lucide-react";
import {
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import { myAccount } from "./core/account";
import { AccountMenu } from "./auth/AccountMenu";
import { AppNotices } from "./menu/AppNotices";
import { KeyringNotice } from "./computer/KeyringNotice";
import { Cowork } from "./cowork/Cowork";
import { type CoworkOpening } from "./cowork/coworkKept";
import { VIEW_KEYS, VIEWS } from "@garam/design/cowork/editor/keys";
import { keys } from "@garam/design/lib/keys";
import type { ViewType } from "@garam/design/cowork/port/model";
import { Chat } from "./chat/Chat";
import { SHOW_BOT } from "./chat/cardsPort";
import type { OfferViews } from "./cowork/CoworkPageScreen";
import { BotProfile, ClusterProfile } from "./bots/BotProfile";
import { Skills } from "./skills/Skills";
import { type BotSkillsSource, SkillsLine } from "./skills/botSkills";
import { ArrivalsPage } from "./inbox/ArrivalsPage";
import { SeatLinkDialog } from "./inbox/SeatLinkDialog";
import { OrgBots } from "./bots/OrgBots";
import { OrgHome } from "./orgs/OrgHome";
import { OrgPeople } from "./orgs/OrgPeople";
import { PageTasksFrame } from "./tasks/PageTasksFrame";
import { TasksPage } from "./tasks/TasksPage";
import { Teams, type TeamsPart } from "./teams/Teams";
import { HeldFor } from "@garam/design/hooks/use-held";
import { InSettings } from "./settings/InSettings";
import {
  type ConsolePlace,
  consolePath,
  consoleScreens,
  useMakesProducts,
  slackRow,
} from "./settings/consoleScreens";
import { useSkills } from "./skills/skillsPort";
import { message } from "./lib/message";
import { useNames } from "./lib/names";
import { type Participant } from "./core/hub";
import { HubAvatar, LooksContext } from "./components/HubAvatar";
import { NodeType } from "./core/coworkCore";
import { useDue } from "./cowork/CoworkItem";
import { FirstBot } from "./bots/FirstBot";
import { FarsContext, useFars } from "./far/useFars";
import { NewBotCard } from "./bots/NewBotCard";
import { failedParts } from "./bots/madeParts";
import { type Core, ListingState, type OpenedChat } from "./core/place";
import { PlaceStateContext } from "./computer/PlaceState";
import { DaemonAnsweredContext } from "./lib/useDaemonRead";
import { useArrivalsCalls } from "./inbox/useArrivalsCalls";
import {
  useUnreadChats,
  useWaitingCount,
  useYoursCount,
} from "./inbox/waiting";
import { SECTION_WORDS } from "@garam/design/settings/sections";
import {
  Settings,
  settingsScreens,
  type SettingsSection,
} from "./settings/Settings";
import { useRemoteOffered } from "./lib/useRemoteOffered";
import { ScreenIndicator } from "./bots/ScreenIndicator";
import { Shell } from "./menu/Shell";
import {
  FRAME_MENU,
  frameRow,
  MENU_WORDS,
  type MenuKey,
  menuOf,
  NESTS,
  YOU,
} from "./menu/shellMenu";
import { NEW_FRAME } from "./frame/flag";
import { CoworkColumn, type ColumnSlots, NO_SLOTS } from "./frame/CoworkColumn";
import { CoworkRecent } from "./frame/CoworkRecent";
import { CoworkTasks } from "./frame/CoworkTasks";
import { NewMenu } from "@garam/design/cowork/home/new-menu";
import { InColumn, ListSlot } from "./menu/ListColumn";
import { head } from "./frame/Head";
import { TeamPeople } from "./frame/TeamPeople";
import { TeamSkills } from "./frame/TeamSkills";
import { canvasImagesOf } from "./cowork/canvasImages";
import { SpaceMenu } from "./menu/SpaceMenu";
import type { PaletteCommand } from "@garam/design/cowork/palette/palette";
import { type Command, Commands } from "./menu/Commands";
import { useShortcuts } from "./menu/shortcuts";
import { SignIn } from "./auth/SignIn";
import { AccountsProvider } from "./auth/SignIns";
import { Store } from "./store/Store";
import { StarsContext, useStoredStars } from "./components/stars";
import { useStored } from "./lib/stored";
import { usePlaces } from "./menu/places";

import { useFormat, useT } from "./i18n";
import { useBotsHere, usePlatform } from "./lib/platform";
import { SetupBots } from "./linux/SetupBots";
import { useSession } from "./auth/useSession";
import { useOrganizations } from "./orgs/useOrganizations";
import { useBotList } from "./bots/useBotList";
import { BotsContent, Loading } from "./bots/BotsContent";
import { useSearchFinds } from "./menu/useSearchFinds";
import { ofOrganization, type Target, useWayBack } from "./menu/useWayBack";
import { HelpProvider } from "./lib/help";
import { LinkOpener } from "./lib/linkOpener";
import { ConnectorsOpener } from "./lib/connectorsOpener";
import { AccountsOpener, accountsRow } from "./lib/accountsOpener";
import { StopSwitchOpener } from "./lib/stopSwitchOpener";
import { Toast, type Undoable } from "./components/Toast";
import { MessageToasts } from "./chat/MessageToasts";
import { UpdateNotice } from "./computer/UpdateNotice";
import { UnsavedDialog } from "./computer/UnsavedDialog";
import {
  type Link,
  LinkScreen,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { useLinkOpening } from "./menu/useLinkOpening";
import { UpdatesProvider } from "./computer/updates";

// The dashboard where nothing else was chosen or kept.
const parseTeamsView = (stored: unknown): TeamsPart =>
  stored === "teams" ? "teams" : "dashboard";

// A screen of the window: one a menu names, an organization's home,
// the Store, Settings, or the card a bot is made with, "first" where it
// is the PC's first.
type View = MenuKey | "home" | "store" | "settings" | "new" | "first";

// The window: the shell holding the column and the screen it names, or
// the sign-in.
export function App({ core }: { core: Core }) {
  return (
    <LinkOpener.Provider value={core.openLink}>
      <HelpProvider core={core}>
        <KeptNotices>
          <Toasts>
            <WithFars core={core} />
          </Toasts>
        </KeptNotices>
      </HelpProvider>
    </LinkOpener.Provider>
  );
}

// The bots of the owner's other PCs, read once for every screen.
function WithFars({ core }: { core: Core }) {
  const fars = useFars(core);
  return (
    <FarsContext.Provider value={fars}>
      <Screens core={core} />
    </FarsContext.Provider>
  );
}

// Where every notice of the window stands.
function Toasts({ children }: { children: ReactNode }) {
  const t = useT();
  return (
    <Toaster label={t("toast.region")} closeLabel={t("toast.close")}>
      {children}
    </Toaster>
  );
}

function Screens({ core }: { core: Core }) {
  const t = useT();
  const remote = useRemoteOffered(core.remote);
  const botsHere = useBotsHere();
  const notSetUp = usePlatform().noBots === "notSetUp";
  const fars = useContext(FarsContext);
  const format = useFormat();
  const due = useDue();
  const botNames = useNames(core);
  // Absent until the first reads say which screen to open on.
  const [view, setViewState] = useHanded<View>("app.view");
  // The view last asked for, set as it is asked: a screen that tells
  // something late reads whether it is still the one asked for, ahead
  // of the render that shows another.
  const askedView = useRef(view);
  const setView = useCallback((to: View) => {
    askedView.current = to;
    setViewState(to);
  }, []);
  const [section, setSection] = useHanded<SettingsSection>(
    "app.section",
    "profile",
  );
  const [open, setOpen] = useHanded<string>("app.bot");
  // The offer form of the organization's Bots is shown.
  const [offering, setOffering] = useHanded("app.offering", false);
  // The search of Settings' lines is open.
  const [settingsFinding, setSettingsFinding] = useState(false);
  // The line of Settings another screen led to, until it is shown.
  const [sought, setSought] = useState<string>();
  const reached = useCallback(() => setSought(undefined), []);
  // The part of the Teams screen shown.
  // Which of the dashboard and the list the person chose, kept on this
  // PC.
  const [teamsView, keepTeamsView] = useStored("teams:view", parseTeamsView);
  const [teamsPart, setTeamsPart] = useHanded<TeamsPart>(
    "app.teams",
    teamsView,
  );
  const chooseTeamsPart = useCallback(
    (part: TeamsPart) => {
      setTeamsPart(part);
      keepTeamsView(() => (part === "dashboard" ? part : "teams"));
    },
    [keepTeamsView],
  );
  // The organization the screen shown is of, which stays where another
  // is chosen; the chosen one until a screen of one is opened.
  const [at, setAt] = useHanded<string>("app.org");
  const {
    signedIn,
    signingIn,
    setSigningIn,
    keyringLocked,
    tryKeyring,
    accountFailure,
    setAccountFailure,
    unreached,
    ended,
    person,
    personFailure,
    readPerson,
    signedInNow,
    rename,
    signOut,
    parting,
    setParting,
    part,
  } = useSession(core);
  const {
    overview,
    readOrganizations,
    orgs,
    org,
    orgId,
    screenOrg,
    screenOrgId,
    orgNames,
    role,
    admin,
  } = useOrganizations(core, { view, at, signedIn, keyringLocked });
  const { state, retry, hub, setHub, looks } = useBotList(core, view, open);
  // The chat a clicked notification opened, a new object each click.
  const [openedChat, setOpenedChat] = useState<OpenedChat>();
  // Whether the dialog a chat is started from is open.
  const [finding, setFinding] = useState(false);
  // Whether the Inbox shows a new message being written.
  // Whether the list of the menu shown is folded out under its row.
  const [folded, setFolded] = useHanded("app.folded", false);
  // What the search asked Cowork and People to open.
  const [opening, setOpening] = useState<CoworkOpening>();
  const [openedTask, setOpenedTask] = useState<string>();
  const [member, setMember] = useState<{ id: string }>();
  const forgetMember = useCallback(() => setMember(undefined), []);
  const [undo, setUndo] = useState<Undoable>();
  const [undoFailure, setUndoFailure] = useState<{
    name: string;
    reason: string;
  }>();
  // Whether the page has already asked the system to admit this
  // account, which it does at most once for the run.
  const admitAsked = useRef(false);
  // The stars are kept for each user apart, so nothing
  // is read or kept until it is known whose they are.
  // What a bot's screens read and give its skills with.
  const skillsFrom: BotSkillsSource | undefined = core.library && {
    library: core.library,
    skills: core.skills,
    account: person?.id,
  };
  // The line a bot's panel beside its chat says of its skills.
  const skillsLineOf = (id: string) => {
    const bot = state.read?.bots.find((one) => one.name === id);
    return (
      bot &&
      skillsFrom && (
        <SkillsLine
          from={skillsFrom}
          bot={bot}
          registrations={core.registrations}
          open={() => {
            enter(screenOf("bots"));
            setOpen(id);
          }}
        />
      )
    );
  };
  const user =
    signedIn === false
      ? "local"
      : signedIn && person
        ? `user:${person.name}`
        : undefined;
  const stars = useStoredStars(user && `${user}:stars`);
  const waiting = useWaitingCount(core, orgId);
  // The chosen organization's screens in the console, to whom has
  // something to do on them; none while a screen is of another.
  const mayApplySkills = useSkills(
    core.skills,
    signedIn ? person?.id : undefined,
    orgId,
  ).data?.mayApply;
  const managed =
    signedIn && org && screenOrgId === orgId
      ? consoleScreens(admin, mayApplySkills)
      : [];
  const makesProducts = useMakesProducts(
    core,
    signedIn && !admin && screenOrgId === orgId ? orgId : undefined,
  );
  const openInConsole = useCallback(
    (of: string, screen?: ConsolePlace) =>
      void core
        .web()
        .then((web) => core.openLink(web + consolePath(of, screen))),
    [core],
  );
  const openCompanyData = useCallback(
    (of: string) => openInConsole(of, "companyData"),
    [openInConsole],
  );
  // With no organization there is nothing of one to be on, but the
  // tasks, which are then the person's own.
  const shown =
    ofOrganization(view) && view !== "tasks" && !screenOrg ? "bots" : view;
  const [yoursPartial, setYoursPartial] = useState(false);
  const arrivals = useArrivalsCalls({
    core,
    cowork: core,
    keeper: signedIn ? core : undefined,
    account: person?.id,
    organizations: orgNames,
  });
  const yours = useYoursCount(arrivals, shown, setYoursPartial);
  const { count: unread, read: unreadChats } = useUnreadChats(
    core,
    shown,
    orgs.map((one) => one.id).join(" "),
  );

  // The app opens on the chats where there is a bot (ADR-0430), and on
  // making the first bot where there is none. Until the daemon answers,
  // its own screen says why.
  useEffect(() => {
    if (view !== undefined || hub === undefined) return;
    // Where no bot runs there is none to make: the chats with the bots
    // of another PC or an organization, else the person's own documents.
    if (!botsHere) {
      if (!fars.pcs) return;
      // A Mac with no bot anywhere begins where one is set up.
      if (notSetUp && !fars.pcs.length && !looks.size) {
        setView("first");
        return;
      }
      if (fars.pcs.length || looks.size) {
        setAt(org?.id);
        setView("chat");
      } else setView("documents");
      return;
    }
    if (!state.read) {
      // A PC whose service is off and whose hub knows no bot has not
      // made one yet: its first screen starts the service itself
      // (ADR-0364, S10·1).
      if (state.blocked?.state === "down" && hub && !looks.size)
        setView("first");
      return;
    }
    // A PC with no bot of its own chats with those of another.
    if (!state.read.bots.length && !looks.size && !fars.pcs) return;
    if (state.read.bots.length || looks.size || fars.pcs?.length) {
      setAt(org?.id);
      setView("chat");
    }
    // Unread participants leave no telling that there is no bot.
    else setView(hub ? "first" : "bots");
  }, [
    view,
    state.read,
    state.blocked,
    hub,
    looks,
    org,
    fars.pcs,
    botsHere,
    notSetUp,
  ]);

  // Back and Forward, which walk the screens shown. What a click or the
  // search had opened goes, as it does on leaving for another screen.
  const leaveRef = useRef<(act: () => void) => void>((act) => act());
  const moved = usePlaces({
    account: user,
    paused: signingIn,
    buttons: core.onWalk,
    leave: useCallback((act: () => void) => leaveRef.current(act), []),
    going: (to) => {
      askedView.current = to as View;
      setOpenedChat(undefined);
      setOpening(undefined);
      setOpenedTask(undefined);
      setMember(undefined);
      setOffering(false);
    },
  });
  const { onOpenBot } = core;
  useEffect(
    () =>
      onOpenBot((name) => {
        moved();
        setView("bots");
        setOpen(name);
      }),
    [onOpenBot],
  );
  // What a card's "Open settings" asks for: the bot's connector settings.
  const [connectorsOf, setConnectorsOf] = useState<string>();
  // One function for good: the page acts when it first appears.
  const connectorsShown = useCallback(() => setConnectorsOf(undefined), []);
  useEffect(() => {
    const show = (event: Event) => {
      moved();
      setView("bots");
      const { detail } = event as CustomEvent<string>;
      setOpen(detail);
      setConnectorsOf(detail);
    };
    addEventListener(SHOW_BOT, show);
    return () => removeEventListener(SHOW_BOT, show);
  }, [moved]);
  const { onOpenChat } = core;
  useEffect(
    () =>
      onOpenChat((chat) => {
        moved();
        setSigningIn(false);
        setView("chat");
        setOpenedChat({ ...chat });
      }),
    [onOpenChat],
  );
  // A garam:// address opens the Inbox, at the request it names where
  // that is the person's (ADR-0426), or Settings at their own Slack
  // account (ADR-0489), and does nothing else. It waits out a sign-in
  // and the making of a bot, the first one included.
  const [linked, setLinked] = useState<Link>();
  // The applications to review are rows of the Inbox that wait.
  const review = () => setView("inbox");
  useLinkOpening(
    core,
    signingIn || view === "new" || shown === "first",
    (link) => {
      moved();
      if (link.screen === LinkScreen.LinkSlack) {
        openConnectors();
        setSought(slackRow(link.organization));
        return;
      }
      setLinked(link);
      setView("inbox");
    },
  );

  // Leaving for another screen forgets what a click or the search had
  // opened.
  // What would leave a screen holding text nothing has sent, held until
  // the person says to drop it.
  const [leaving, setLeaving] = useState<() => void>();
  const passing = useRef(false);
  const leave = (act: () => void) => {
    if (!passing.current && hasUnsaved()) setLeaving(() => act);
    else act();
  };
  useLayoutEffect(() => {
    leaveRef.current = leave;
  });
  const go = (to: View, then?: () => void) =>
    leave(() => {
      setSigningIn(false);
      setOpenedChat(undefined);
      setOpening(undefined);
      setOpenedTask(undefined);
      setMember(undefined);
      setView(to);
      then?.();
    });
  const newBot = () => go("new");
  // Opens the chat with a bot, the one place a bot is talked to
  // (ADR-0365).
  const chatWith = (bot: string, work?: string, chat?: string) =>
    go("chat", () =>
      setOpenedChat({ participant: bot, message: "", work, chat }),
    );
  // A bot just made opens in its chat.
  const created = (bot: Participant) => {
    setHub((all) => [...(all ?? []), bot]);
    retry();
    // A bot that was not given all it was to is shown on its own screen,
    // which says so (A-6).
    if (failedParts(bot.id).length === 0) return chatWith(bot.id);
    go("bots", () => setOpen(bot.id));
  };
  const showSection = (to: SettingsSection) => {
    // The screen already shown keeps what is being written on it.
    if (shown === "settings" && !signingIn && to === section) return;
    go("settings", () => setSection(to));
  };

  // The menu the screen shown is of; absent until the first reads say
  // which screen to open on.
  const active: Target["menu"] | undefined =
    shown === "new" || shown === "first" ? "bots" : shown;
  // The screen a menu opens, in the organization given where it is an
  // organization's.
  const screenOf = (menu: Target["menu"], of = screenOrg?.id): Target => ({
    space: ofOrganization(menu) ? (of ?? YOU) : YOU,
    menu,
  });
  const orgName = (id: string) => orgNames.get(id) ?? "";
  const wordOf = (menu: Target["menu"]) =>
    t(
      menu === "settings"
        ? "shell.settings"
        : menu === "store"
          ? "menu.store"
          : menu === "home"
            ? "orgHome.title"
            : MENU_WORDS[menu],
    );

  // Opens a screen; it changes no chosen organization. The menu's list
  // then folds out under its row where drill asks.
  const enter = (
    to: Target,
    how: {
      drill: boolean;
      section?: SettingsSection;
      // The page the screen opens on.
      opening?: CoworkOpening;
      // The task the screen opens on.
      task?: string;
    } = { drill: true },
  ) =>
    leave(() => {
      // Asked once: what follows is the same move.
      const asked = passing.current;
      passing.current = true;
      setFolded(!how.drill);
      if (to.space !== YOU) setAt(to.space);
      if (to.menu === "settings") showSection(how.section ?? "profile");
      else go(to.menu);
      if (how.opening) setOpening(how.opening);
      if (how.task) setOpenedTask(how.task);
      passing.current = asked;
    });
  // Signing out from the menu without reaching garam shows the screen
  // that says so.
  // biome-ignore lint/correctness/useExhaustiveDependencies: once, as it happens
  useEffect(() => {
    if (unreached) enter(screenOf("settings"));
  }, [unreached]);
  // A sign-in that garam ended asks for the next one at once.
  // biome-ignore lint/correctness/useExhaustiveDependencies: once, as it happens
  useEffect(() => {
    if (ended) setSigningIn(true);
  }, [ended]);
  // Where remote use is offered and no other PC is connected, a PC with
  // no bot says how to use another's.
  const openDevices =
    fars.offered && fars.pcs?.length === 0
      ? () => showSection("devices")
      : undefined;
  const openAccounts = () =>
    enter(screenOf("settings"), { drill: true, section: "ai" });
  const openAccountsAt = (harness?: string) => {
    openAccounts();
    if (harness) setSought(accountsRow(harness));
  };
  const openStopSwitch = () => {
    enter(screenOf("settings"), { drill: true, section: "automations" });
    setSought("stop-switch");
  };
  const openConnectors = () =>
    enter(screenOf("settings"), { drill: true, section: "connectors" });
  // Inside the chosen organization's Cowork the menu is Cowork's own
  // (ADR-0423), and its way back leads where it was entered from.
  const coworkMenu =
    !NEW_FRAME && active === "cowork" && !signingIn && screenOrgId === orgId;
  // Settings replaces the menu with its own in the same way.
  const settingsMenu = shown === "settings" && !signingIn;
  const { beforeCowork, beforeSettings, goBack } = useWayBack({
    active,
    signingIn,
    screenOrgId,
    orgId,
    folded,
    screenOf,
    enter,
  });
  // Which Cowork a page is in: an organization's, or the person's own
  // documents.
  const coworkOf = (space: string): Target => ({
    space,
    menu: space === YOU ? "documents" : "cowork",
  });
  // A task's page is read in its space's Cowork.
  const openCowork = (space: string, page: string, comment?: string) =>
    enter(coworkOf(space), { drill: true, opening: { id: page, comment } });
  // The organization's bots, where one of them is offered to it: a list
  // under Teams, which no menu row opens.
  const openOrgBots = () => {
    enter(screenOf("teams", orgId));
    chooseTeamsPart("bots");
  };
  // Ctrl+K lists the screens and what they can do.
  const [commandsOpen, setCommandsOpen] = useState(false);
  // How the open Cowork page shows its pages another way.
  const [showView, setShowView] = useState<(view: ViewType) => void>();
  const offerViews = useCallback<OfferViews>(
    (show) => setShowView(() => show),
    [],
  );
  const [coworkCommands, setCoworkCommands] = useState<PaletteCommand[]>();
  const offerCommands = useCallback(
    (offered?: PaletteCommand[]) => setCoworkCommands(offered),
    [],
  );
  const menus = NEW_FRAME ? [...FRAME_MENU] : menuOf(!!org);
  // The screen a row of the menu opens. Of the new frame's, the teams
  // of a person in no organization are their own bots and their Cowork
  // their own documents.
  const rowOpens = (menu: MenuKey) =>
    screenOf(
      !NEW_FRAME || org
        ? menu
        : menu === "teams"
          ? "bots"
          : menu === "cowork"
            ? "documents"
            : menu,
      orgId,
    );
  const coworkHead = head<MenuKey>({
    title: "frame.cowork",
    column: true,
    tabs: [
      ...(org
        ? [{ view: "cowork" as const, label: "frame.recent" as const }]
        : []),
      { view: "documents", label: "frame.documents" },
      { view: "tasks", label: "frame.tasks" },
    ],
    current: shown as MenuKey,
    pick: (menu) => enter(screenOf(menu, orgId)),
  });
  const teamHead = head<MenuKey>({
    title: "frame.teams",
    tabs: [
      { view: org ? "teams" : "bots", label: "frame.people" },
      ...(core.library
        ? [{ view: "skills" as const, label: "frame.skills" as const }]
        : []),
    ],
    current: shown as MenuKey,
    pick: (menu) => enter(screenOf(menu, orgId)),
  });
  // The search was asked for Cowork's pages and files alone.
  const [pagesOnly, setPagesOnly] = useState(false);
  useShortcuts({
    k: () => {
      setPagesOnly(false);
      setCommandsOpen((now) => !now);
    },
  });
  // Where each space's Cowork puts its part of the new frame's column.
  const [slots, setSlots] = useState(NO_SLOTS);
  const setSlotOf = useMemo(() => {
    const set = (name: keyof ColumnSlots) => (element: HTMLElement | null) =>
      setSlots((now) =>
        now[name] === element ? now : { ...now, [name]: element },
      );
    return {
      favorites: set("favorites"),
      mine: set("mine"),
      ours: set("ours"),
    };
  }, []);
  const slotOf = (space: string) => (space === YOU ? slots.mine : slots.ours);
  // Counted up to read the other space's list again.
  const [awayRead, setAwayRead] = useState(0);
  // Whether the frame asked the tasks for the window of a new one.
  const [writingTask, setWritingTask] = useState(false);
  // The Cowork the commands act on: the screen's organization's, and on
  // a screen of the person's own their documents, whatever organization
  // is chosen.
  const coworkAt = ofOrganization(shown) ? (screenOrg?.id ?? YOU) : YOU;
  const inCowork = shown === "cowork" || shown === "documents";
  // Shows Cowork and has it do one thing of its own.
  const askCowork = (ask: Extract<CoworkOpening, { ask: unknown }>["ask"]) => {
    enter(coworkOf(coworkAt));
    setOpening({ ask });
  };
  // The new frame lists both spaces beside Cowork and its tasks.
  const listsCowork =
    NEW_FRAME &&
    !signingIn &&
    (inCowork || shown === "tasks") &&
    (!ofOrganization(shown) || screenOrgId === orgId);
  const otherSpace = coworkAt === YOU ? orgId : YOU;
  // Has a space's Cowork do one thing, or open one page.
  const askSpace = (space: string, opening: CoworkOpening) =>
    enter(coworkOf(space), { drill: true, opening });
  const giveTask = core.tasks
    ? () => {
        setWritingTask(true);
        enter(screenOf("tasks", orgId));
      }
    : undefined;
  // The one button of the new frame that makes something.
  const newMenu = () => (
    <NewMenu
      words={{
        make: t("frame.new"),
        place: t("frame.place"),
        document: t("frame.newDocument"),
        folder: t("frame.newFolder"),
        upload: t("frame.upload"),
        task: t("frame.newTask"),
      }}
      places={[
        { id: YOU, name: wordOf("documents"), seen: t("frame.onlyMe") },
        ...(orgId
          ? [
              {
                id: orgId,
                name: orgName(orgId),
                seen: t("frame.everyone", { name: orgName(orgId) }),
              },
            ]
          : []),
      ]}
      onDocument={(space) => askSpace(space, { ask: "top" })}
      onFolder={(space) => askSpace(space, { ask: "folder" })}
      onUpload={
        core.files
          ? (space, files) => askSpace(space, { upload: files })
          : undefined
      }
      onTask={giveTask}
    />
  );
  // Cowork's first tab, and the head over a space's home.
  const homeIn = () =>
    listsCowork
      ? {
          head: coworkHead(newMenu()),
          list:
            shown === "cowork" || shown === "documents" ? (
              <CoworkRecent
                // The Documents tab lists everything there is.
                key={shown}
                all={shown === "documents"}
                core={core}
                spaces={[
                  ...(orgId ? [{ id: orgId, name: orgName(orgId) }] : []),
                  { id: YOU, name: wordOf("documents") },
                ]}
                openPage={(at, id) => askSpace(at, { id })}
                newDocument={() => askSpace(YOU, { ask: "top" })}
                giveTask={giveTask}
                openTask={(org, task) =>
                  enter(screenOf("tasks", org || orgId), {
                    drill: true,
                    task,
                  })
                }
              />
            ) : undefined,
        }
      : undefined;
  // A space's Cowork: the screen shown, or with `away` its list alone.
  const coworkIn = (space: string, away?: (opening: CoworkOpening) => void) => (
    <Cowork
      key={away ? `${space} ${awayRead}` : space}
      core={core}
      space={space}
      inMenu={coworkMenu}
      title={space === YOU ? wordOf("documents") : orgName(space)}
      canvasImages={
        space === YOU ? (id) => canvasImagesOf(core, id) : undefined
      }
      opening={away ? undefined : opening}
      home={away ? undefined : homeIn()}
      column={
        listsCowork
          ? {
              heading: space === YOU ? wordOf("documents") : orgName(space),
              favorites: slots.favorites,
            }
          : undefined
      }
      away={away}
      otherTrash={
        listsCowork && !away && otherSpace !== undefined
          ? {
              space: otherSpace,
              name:
                otherSpace === YOU ? wordOf("documents") : orgName(otherSpace),
              changed: () => setAwayRead((n) => n + 1),
            }
          : undefined
      }
      openLink={core.openLink}
      offerViews={away ? undefined : offerViews}
      offerCommands={away ? undefined : offerCommands}
      taskFrame={
        away
          ? undefined
          : (of) => (
              <PageTasksFrame
                {...of}
                sidePane={NEW_FRAME}
                open={(org, task) =>
                  enter(screenOf("tasks", org || screenOrg?.id), {
                    drill: true,
                    task,
                  })
                }
              />
            )
      }
      account={person?.id}
      accountFailure={personFailure && t("shell.readPersonFailed")}
      readAccount={readPerson}
    />
  );
  // The chosen organization's Cowork, from its row in the menu.
  const askOrgCowork = (ask: "folder" | "trash") => {
    if (!orgId) return;
    enter(coworkOf(orgId));
    setOpening({ ask });
  };
  // The new frame has one search over both spaces' documents.
  const { found, mine } = useSearchFinds(
    core,
    commandsOpen,
    coworkAt,
    orgId,
    NEW_FRAME && orgId ? (coworkAt === YOU ? orgId : YOU) : undefined,
  );
  const openMine = (id: string) => () => {
    enter(coworkOf(coworkAt));
    setOpening({ id });
  };
  const commands: Command[] = [
    ...(mine?.schedule ?? []).map((node): Command => ({
      key: `schedule:${node.id}`,
      label: node.name,
      group: "schedule",
      icon: <CalendarIcon />,
      where: node.schedule
        ? format.dateTime(node.schedule.start, {
            month: "short",
            day: "numeric",
            weekday: "short",
            hour: "numeric",
            minute: "2-digit",
          })
        : undefined,
      run: openMine(node.id),
    })),
    ...(mine?.todos ?? []).map((node): Command => ({
      key: `todo:${node.id}`,
      label: node.name,
      group: "todos",
      icon: <SquareCheckBigIcon />,
      where: due(node.todo?.due) || undefined,
      run: openMine(node.id),
    })),
    ...found.pages.map((page): Command => ({
      key: `page:${page.space}:${page.id}`,
      label: page.name,
      group: "pages",
      icon: <FileTextIcon />,
      // In Cowork a page is told apart by the one above it, and in the
      // new frame by its space too.
      where: NEW_FRAME
        ? [wordOf(coworkOf(page.space).menu), page.above]
            .filter(Boolean)
            .join(" / ")
        : inCowork
          ? page.above
          : wordOf(coworkOf(coworkAt).menu),
      run: () => {
        enter(coworkOf(page.space));
        setOpening({ id: page.id });
      },
    })),
    ...(inCowork && showView ? VIEWS : []).map((view, i): Command => ({
      key: `view:${view}`,
      label: t("commands.viewAs", { view: t(`cowork.ui.view.${view}`) }),
      group: "view",
      icon: <ZapIcon />,
      keys: keys(VIEW_KEYS[i]!),
      run: () => showView?.(view),
    })),
    ...(inCowork ? (coworkCommands ?? []) : []).map((one): Command => ({
      key: `cowork:${one.id}`,
      label: one.label,
      group: "commands",
      icon: <FolderIcon />,
      where: wordOf(coworkOf(coworkAt).menu),
      run: one.run,
    })),
    ...(state.read?.bots ?? []).map((bot): Command => ({
      key: `bot:${bot.name}`,
      label: botNames(bot.name),
      group: "bots",
      icon: <HubAvatar id={bot.name} size={18} />,
      where: t("menu.mybots"),
      run: () => {
        enter(screenOf("bots"));
        setOpen(bot.name);
      },
    })),
    ...found.people.map((one): Command => ({
      key: `person:${one.id}`,
      label: one.name,
      group: "people",
      icon: <UserIcon />,
      where: t("menu.people"),
      run: () => {
        enter(screenOf("teams", orgId));
        setTeamsPart("people");
        setMember({ id: one.id });
      },
    })),
    ...settingsScreens(org, remote, botsHere).map((to): Command => ({
      key: `settings:${to}`,
      label: t(SECTION_WORDS[to]),
      group: "settings",
      icon: <SettingsIcon />,
      where: t("shell.settings"),
      run: () => enter(screenOf("settings"), { drill: true, section: to }),
    })),
    ...managed.map((to): Command => ({
      key: `console:${to}`,
      label: t(SECTION_WORDS[to]),
      group: "settings",
      icon: <SettingsIcon />,
      where: t("shell.console"),
      run: () => org && openInConsole(org.id, to),
    })),
    ...menus.map((menu): Command => {
      const Icon = MENU_ICONS[menu];
      return {
        key: `go:${menu}`,
        label: wordOf(menu),
        group: "go",
        icon: <Icon />,
        run: () => enter(rowOpens(menu)),
      };
    }),
    ...(org
      ? [
          {
            key: "org:bots",
            label: t("orgBots.command"),
            group: "go" as const,
            icon: <BotIcon />,
            run: openOrgBots,
          },
        ]
      : []),
    {
      key: "go:store",
      label: t("menu.store"),
      group: "go",
      icon: <StoreIcon />,
      run: () => enter(screenOf("store")),
    },
    ...(
      [
        ["home", "cowork.home", <HouseIcon />],
        ["page", "cowork.ui.newPage", <FilePlusIcon />],
        [NodeType.NodeChatRoom, "cowork.newRoom", <MessagesSquareIcon />],
        [NodeType.NodeSchedule, "cowork.newSchedule", <CalendarIcon />],
        [NodeType.NodeCanvas, "cowork.newCanvas", <PenToolIcon />],
        ["trash", "cowork.trash", <Trash2Icon />],
      ] as const
    ).map(([ask, word, icon]): Command => ({
      key: `cowork:${ask}`,
      label: t(word),
      group: "commands",
      icon,
      where: wordOf(coworkOf(coworkAt).menu),
      run: () => askCowork(ask),
    })),
  ];
  // The bot's row and screen say what follows a pause.
  const paused = (done: Undoable) => {
    setUndo(done);
    retry();
  };
  const dismiss = useCallback(() => setUndo(undefined), []);
  const takeBack = (name: string) => {
    setUndo(undefined);
    setUndoFailure(undefined);
    core.start(name).then(retry, (error: unknown) => {
      setUndoFailure({ name, reason: message(error, t) });
    });
  };

  const openOwnConsole =
    org && (managed.length || makesProducts)
      ? () =>
          openInConsole(
            org.id,
            admin ? undefined : mayApplySkills ? "skills" : "products",
          )
      : undefined;
  const coworkMore = (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          data-more
          variant="ghost"
          size="icon-xs"
          aria-label={t("cowork.menuMore")}
          title={t("cowork.menuMore")}
        >
          <MoreHorizontalIcon aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-auto">
        <DropdownMenuItem onSelect={() => askOrgCowork("folder")}>
          {t("cowork.ui.newFolder")}
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={() => askOrgCowork("trash")}>
          {t("cowork.trash")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
  const newChat = // Where no bot runs, "+" stands only where there
    // is one of elsewhere to chat with.
    (botsHere || fars.bots.length > 0 || looks.size > 0) && (
      <Button
        variant="ghost"
        size="icon-xs"
        className="text-muted-foreground"
        aria-label={t("chat.new")}
        title={t("chat.new")}
        aria-haspopup="dialog"
        onClick={() => {
          const ask = () => {
            setFolded(false);
            setFinding(true);
          };
          if (shown === "chat") ask();
          else go("chat", ask);
        }}
      >
        <PlusIcon aria-hidden className="size-4" />
      </Button>
    );
  const action =
    active === "documents" ? (
      <>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              data-more
              variant="ghost"
              size="icon-xs"
              aria-label={t("cowork.ui.more")}
              title={t("cowork.ui.more")}
            >
              <MoreHorizontalIcon aria-hidden />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="w-auto">
            <DropdownMenuItem onSelect={() => askCowork("folder")}>
              {t("cowork.ui.newFolder")}
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => askCowork("home")}>
              {t("cowork.home")}
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => askCowork("trash")}>
              {t("cowork.trash")}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </>
    ) : (
      active === "teams" &&
      teamsPart === "bots" &&
      botsHere && (
        <Button
          variant="ghost"
          size="icon-xs"
          aria-label={t("orgBots.offer")}
          title={t("orgBots.offer")}
          onClick={() => setOffering(true)}
        >
          <PlusIcon aria-hidden />
        </Button>
      )
    );
  // The new frame's heads over the screens the old menus show.
  const underCowork = (screen: ReactNode, headed = true) =>
    NEW_FRAME ? (
      <>
        {headed && coworkHead()}
        <div className="flex min-h-0 flex-1 flex-col">{screen}</div>
      </>
    ) : (
      screen
    );
  const underTeam = (today: ReactNode) =>
    NEW_FRAME ? (
      <TeamPeople
        head={teamHead}
        today={today}
        action={shown === "teams" && action}
      />
    ) : (
      today
    );

  const screens = (
    <StarsContext.Provider value={stars}>
      <LooksContext.Provider value={looks}>
        <PlaceStateContext.Provider
          value={
            state.blocked?.state ??
            (state.read ? ListingState.ListingRead : undefined)
          }
        >
          <HeldFor account={signedIn === false ? "" : person?.id}>
            <AccountsProvider core={core}>
              <UpdatesProvider core={core}>
                <Shell
                  held={{
                    org: ofOrganization(shown) ? (screenOrg?.id ?? "") : "",
                    screen: signingIn ? "signIn" : (shown ?? ""),
                  }}
                  bleed={
                    ((shown === "chat" ||
                      shown === "settings" ||
                      shown === "teams" ||
                      shown === "tasks" ||
                      shown === "skills" ||
                      shown === "inbox" ||
                      shown === "cowork" ||
                      shown === "documents") &&
                      !signingIn) ||
                    // My bots fills the room once its bots are read.
                    (shown === "bots" &&
                      !signingIn &&
                      !state.blocked &&
                      !!state.read)
                  }
                  wide={
                    (shown === "home" ||
                      shown === "store" ||
                      shown === "chat") &&
                    !signingIn
                  }
                  full={shown === "new" && !signingIn}
                  // A screen of another organization than the menu's
                  // keeps its list beside itself.
                  nests={
                    coworkMenu ||
                    settingsMenu ||
                    (!!active &&
                      (NESTS.has(active as MenuKey) ||
                        (NEW_FRAME &&
                          (active === "cowork" || active === "tasks"))) &&
                      (!ofOrganization(active) || screenOrgId === orgId))
                  }
                  column={
                    <SpaceMenu
                      orgs={orgs}
                      org={org}
                      // The screen shown stays, but the tasks, which open
                      // on the chosen one's list; the organization's home
                      // opens from its name.
                      choose={(id) =>
                        leave(() => {
                          if (shown === "tasks") {
                            setOpenedTask(undefined);
                            setAt(id);
                          }
                          void core
                            .chooseOrganization(id)
                            .then(readOrganizations, readOrganizations);
                        })
                      }
                      listOpened={() => void readOrganizations()}
                      join={() =>
                        enter(screenOf("settings"), {
                          drill: true,
                          section: "join",
                        })
                      }
                      home={() => enter(screenOf("home", orgId))}
                      items={menus}
                      current={
                        active === "settings" ||
                        active === "store" ||
                        active === "home" ||
                        (ofOrganization(active) && screenOrgId !== orgId)
                          ? undefined
                          : NEW_FRAME && active
                            ? frameRow(active)
                            : active
                      }
                      open={!folded}
                      fold={(out) => setFolded(!out)}
                      pick={(menu) => enter(rowOpens(menu))}
                      waiting={org ? waiting : 0}
                      yours={yours}
                      yoursPartial={yoursPartial}
                      unread={unread}
                      search={() => {
                        setPagesOnly(false);
                        setCommandsOpen(true);
                      }}
                      settings={(section) =>
                        enter(screenOf("settings"), { drill: true, section })
                      }
                      settingsCurrent={settingsMenu}
                      openConsole={openOwnConsole}
                      entered={
                        settingsMenu
                          ? {
                              title: t("prefs.title"),
                              back: {
                                onSelect: () => goBack(beforeSettings.current),
                              },
                              find: {
                                label: t("prefs.find"),
                                run: () => setSettingsFinding(true),
                              },
                            }
                          : coworkMenu
                            ? {
                                title: wordOf("cowork"),
                                back: {
                                  onSelect: () => goBack(beforeCowork.current),
                                },
                                find: {
                                  label: t("cowork.find"),
                                  run: () => {
                                    setPagesOnly(true);
                                    setCommandsOpen(true);
                                  },
                                },
                              }
                            : undefined
                      }
                      coworkMore={coworkMore}
                      account={
                        <>
                          {keyringLocked && (
                            <KeyringNotice core={core} done={tryKeyring} />
                          )}
                          {signedIn !== undefined &&
                            (signedIn || !signingIn) && (
                              <AccountMenu
                                signedIn={signedIn}
                                person={person}
                                signIn={() => setSigningIn(true)}
                                signOut={signOut}
                                store={() => enter(screenOf("store"))}
                              />
                            )}
                        </>
                      }
                      newChat={newChat}
                      action={action}
                      list={
                        !NEW_FRAME
                          ? undefined
                          : shown === "chat"
                            ? { label: t("menu.chat"), action: newChat }
                            : {}
                      }
                    />
                  }
                  banner={<ScreenIndicator core={core} />}
                >
                  {listsCowork && (
                    <>
                      <InColumn>
                        <CoworkColumn
                          slot={setSlotOf}
                          trash={() => askCowork("trash")}
                        />
                      </InColumn>
                      {(orgId ? [YOU, orgId] : [YOU])
                        .filter(
                          (space) =>
                            !(inCowork && space === coworkAt) && slotOf(space),
                        )
                        .map((space) => (
                          <ListSlot.Provider key={space} value={slotOf(space)}>
                            {coworkIn(space, (opening) =>
                              enter(coworkOf(space), { drill: true, opening }),
                            )}
                          </ListSlot.Provider>
                        ))}
                    </>
                  )}
                  <UpdateNotice core={core} />
                  <AppNotices
                    core={core}
                    space={ofOrganization(shown) ? (screenOrg?.id ?? YOU) : YOU}
                    organizations={orgNames}
                    account={accountFailure}
                    dismissAccount={() => setAccountFailure(undefined)}
                    personFailure={personFailure}
                    personSaid={shown === "cowork"}
                    undo={undoFailure}
                    dismissUndo={() => setUndoFailure(undefined)}
                    keyringLocked={keyringLocked}
                  />
                  {leaving && (
                    <InSettings>
                      <ConfirmDialog
                        title={t("shell.leaveAsk")}
                        description={t("shell.leaveLoses")}
                        confirm={t("shell.leave")}
                        onConfirm={() => {
                          setLeaving(undefined);
                          passing.current = true;
                          leaving();
                          passing.current = false;
                        }}
                        onClose={() => setLeaving(undefined)}
                      />
                    </InSettings>
                  )}
                  {signingIn ? (
                    <SignIn
                      core={core}
                      ended={ended}
                      done={() => {
                        signedInNow();
                        // Another account may have signed in with no sign-out,
                        // which leaves nothing else here changed.
                        void readOrganizations();
                      }}
                      back={() => setSigningIn(false)}
                    />
                  ) : shown === "first" && notSetUp && core.linux ? (
                    <SetupBots port={core.linux} />
                  ) : shown === "first" ? (
                    <FirstBot
                      core={core}
                      created={created}
                      openDevices={openDevices}
                    />
                  ) : shown === "new" ? (
                    <NewBotCard
                      core={core}
                      created={created}
                      openAccounts={openAccounts}
                      cancel={() => go("bots")}
                    />
                  ) : shown === "chat" ? (
                    <Chat
                      core={core}
                      toldUnreached={
                        personFailure !== undefined &&
                        saysUnreached(personFailure, t)
                      }
                      finding={finding}
                      setFinding={setFinding}
                      opened={openedChat}
                      newBot={newBot}
                      signInToClaude={openAccounts}
                      openDevices={openDevices}
                      organizations={orgs}
                      cowork={core}
                      openCowork={openCowork}
                      openLink={core.openLink}
                      openTask={(org, task) =>
                        enter(screenOf("tasks", org || screenOrg?.id), {
                          drill: true,
                          task,
                        })
                      }
                      profile={({ id, cluster }, close, quote) =>
                        cluster ? (
                          <ClusterProfile
                            key={id}
                            core={core}
                            bot={cluster}
                            close={close}
                          />
                        ) : (
                          <BotProfile
                            key={id}
                            core={core}
                            name={id}
                            bot={state.read?.bots.find(
                              (bot) => bot.name === id,
                            )}
                            now={Date.now()}
                            changed={retry}
                            paused={paused}
                            close={close}
                            quote={quote}
                            skillsLine={skillsLineOf(id)}
                          />
                        )
                      }
                    />
                  ) : shown === "inbox" ? (
                    <ArrivalsPage
                      core={core}
                      cowork={core}
                      registrations={core.registrations}
                      seats={signedIn ? core : undefined}
                      keeper={signedIn ? core : undefined}
                      organizations={orgNames}
                      newAccount={openAccounts}
                      account={person?.id}
                      openTask={(org, task) =>
                        enter(screenOf("tasks", org || screenOrg?.id), {
                          drill: true,
                          task,
                        })
                      }
                      openPage={(org, page, comment) =>
                        openCowork(org || YOU, page, comment)
                      }
                      openChat={(participant) =>
                        go("chat", () =>
                          setOpenedChat({ participant, message: "" }),
                        )
                      }
                      openLink={core.openLink}
                      openCompanyData={openCompanyData}
                    />
                  ) : inCowork ? (
                    underCowork(
                      NEW_FRAME ? (
                        <ListSlot.Provider value={slotOf(coworkAt)}>
                          {coworkIn(coworkAt)}
                        </ListSlot.Provider>
                      ) : (
                        coworkIn(coworkAt)
                      ),
                      !listsCowork,
                    )
                  ) : shown === "skills" && core.library ? (
                    NEW_FRAME ? (
                      <TeamSkills
                        head={teamHead}
                        library={core.library}
                        skills={core.skills}
                        account={person?.id}
                      />
                    ) : (
                      <Skills
                        library={core.library}
                        skills={core.skills}
                        account={person?.id}
                      />
                    )
                  ) : shown === "home" && screenOrg ? (
                    <OrgHome
                      key={screenOrg.id}
                      core={core}
                      org={screenOrg}
                      account={person?.id ?? ""}
                      review={review}
                      openNode={(id) => {
                        enter(screenOf("cowork"));
                        setOpening({ id });
                      }}
                      // With nothing for today the organization opens
                      // on the chats (ADR-0364, S3·1), unless the
                      // person has left the home by the time that is
                      // read.
                      nothing={() => {
                        if (askedView.current === "home")
                          enter(screenOf("chat"));
                      }}
                    />
                  ) : shown === "tasks" ? (
                    NEW_FRAME ? (
                      // The column is Cowork's list here, and the
                      // tasks keep theirs beside themselves.
                      <ListSlot.Provider value={null}>
                        <CoworkTasks
                          head={() => coworkHead(newMenu())}
                          write={writingTask}
                          written={() => setWritingTask(false)}
                          key={screenOrg?.id ?? ""}
                          core={core}
                          org={screenOrg?.id ?? ""}
                          name={screenOrg?.name ?? ""}
                          openPage={openCowork}
                          opened={openedTask}
                          seen={() => setOpenedTask(undefined)}
                          leftOut={state.read?.bots.some(
                            (bot) =>
                              !!bot.harness &&
                              bot.harness !== "claude-code" &&
                              bot.harness !== "codex",
                          )}
                        />
                      </ListSlot.Provider>
                    ) : (
                      <TasksPage
                        key={screenOrg?.id ?? ""}
                        core={core}
                        org={screenOrg?.id ?? ""}
                        name={screenOrg?.name ?? ""}
                        openPage={openCowork}
                        opened={openedTask}
                        seen={() => setOpenedTask(undefined)}
                        leftOut={state.read?.bots.some(
                          (bot) =>
                            !!bot.harness &&
                            bot.harness !== "claude-code" &&
                            bot.harness !== "codex",
                        )}
                      />
                    )
                  ) : shown === "teams" && screenOrg ? (
                    underTeam(
                      <Teams
                        key={screenOrg.id}
                        core={core}
                        account={person?.id}
                        orgName={screenOrg.name}
                        openSkill={(page) => openCowork(screenOrg.id, page)}
                        org={screenOrg.id}
                        part={teamsPart}
                        show={chooseTeamsPart}
                        showMember={(id, bot) => {
                          setTeamsPart(bot ? "bots" : "people");
                          setMember({ id });
                        }}
                      >
                        {teamsPart === "bots" ? (
                          <OrgBots
                            key={screenOrg.id}
                            core={core}
                            org={screenOrg}
                            offering={offering}
                            setOffering={setOffering}
                            bots={state.read?.bots}
                            botsChanged={retry}
                            paused={paused}
                            chat={chatWith}
                            opened={member}
                            onOpened={forgetMember}
                          />
                        ) : (
                          <OrgPeople
                            key={screenOrg.id}
                            core={core}
                            org={screenOrg}
                            role={role?.org === screenOrg.id ? role.role : ""}
                            admin={!!admin}
                            manage={() =>
                              openInConsole(screenOrg.id, "members")
                            }
                            changed={readOrganizations}
                            opened={member}
                            onOpened={forgetMember}
                            chat={chatWith}
                          />
                        )}
                      </Teams>,
                    )
                  ) : shown === "store" ? (
                    <Store core={core} />
                  ) : shown === "settings" ? (
                    <Settings
                      core={core}
                      leave={leave}
                      section={section}
                      show={showSection}
                      org={org}
                      console={managed}
                      openConsole={(to) => org && openInConsole(org.id, to)}
                      openConsoleHome={NEW_FRAME ? openOwnConsole : undefined}
                      finding={settingsFinding}
                      setFinding={setSettingsFinding}
                      sought={sought}
                      reached={reached}
                      openChat={chatWith}
                      newBot={newBot}
                      overview={overview}
                      changed={readOrganizations}
                      account={{
                        signedIn,
                        person,
                        signIn: () => setSigningIn(true),
                        signOut,
                        unreached,
                        rename,
                        openAccount: async () => {
                          await core.openLink(
                            myAccount(await core.web(), person?.id),
                          );
                        },
                      }}
                    />
                  ) : shown === undefined && state.read ? (
                    <Loading />
                  ) : (
                    underTeam(
                      <BotsContent
                        newBot={newBot}
                        state={state}
                        retry={retry}
                        core={core}
                        open={open}
                        setOpen={setOpen}
                        paused={paused}
                        admitAsked={admitAsked}
                        chat={chatWith}
                        skills={skillsFrom}
                        org={org}
                        showConnectors={
                          connectorsOf === open ? connectorsShown : undefined
                        }
                      />,
                    )
                  )}
                  <Commands
                    commands={
                      pagesOnly
                        ? commands.filter((one) => one.group === "pages")
                        : commands
                    }
                    open={commandsOpen}
                    setOpen={(to) => {
                      setCommandsOpen(to);
                      if (!to) setPagesOnly(false);
                    }}
                    cowork={inCowork}
                    asks={pagesOnly ? t("cowork.find") : undefined}
                  />
                  <MessageToasts
                    core={core}
                    read={unreadChats}
                    open={(bot, chat) => chatWith(bot, undefined, chat)}
                  />
                  {undo && (
                    <Toast done={undo} undo={takeBack} dismiss={dismiss} />
                  )}
                  <UnsavedDialog
                    open={!!parting}
                    about="shell.unsaved.signOutAbout"
                    goLabel="shell.unsaved.signOut"
                    written={parting?.written ?? []}
                    copy={core.copy}
                    stay={() => setParting(undefined)}
                    go={() => {
                      setParting(undefined);
                      parting?.end();
                    }}
                    discarded={() => parting && void part(parting.end)}
                  />
                </Shell>
                {linked && signedIn && overview && (
                  <SeatLinkDialog
                    core={core}
                    participants={core.participants}
                    link={linked}
                    organizations={orgNames}
                    addAccount={openAccounts}
                    close={() => setLinked(undefined)}
                  />
                )}
              </UpdatesProvider>
            </AccountsProvider>
          </HeldFor>
        </PlaceStateContext.Provider>
      </LooksContext.Provider>
    </StarsContext.Provider>
  );
  return (
    <ConnectorsOpener.Provider value={openConnectors}>
      <StopSwitchOpener.Provider value={openStopSwitch}>
        <AccountsOpener.Provider value={openAccountsAt}>
          <DaemonAnsweredContext.Provider value={state.read?.at}>
            {screens}
          </DaemonAnsweredContext.Provider>
        </AccountsOpener.Provider>
      </StopSwitchOpener.Provider>
    </ConnectorsOpener.Provider>
  );
}
