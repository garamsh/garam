import { useBusyHands, useHanded } from "@garam/design/hooks/use-handed";
import { Toaster } from "@garam/design/ui/toast";
import { KeptNotices } from "./chat/KeptNotices";
import { orgMailCore } from "./core/orgMail";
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
import { Skeleton } from "@garam/design/ui/skeleton";
import {
  type ReactNode,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import { DELETE_ACCOUNT, type Person } from "./core/account";
import { AccountMenu } from "./auth/AccountMenu";
import { type AccountFailure, AppNotices } from "./menu/AppNotices";
import { KeyringNotice } from "./computer/KeyringNotice";
import {
  Cowork,
  type CoworkOpening,
  dropCowork,
  keepCowork,
  strandedCowork,
  type Written,
} from "./cowork/Cowork";
import { VIEW_KEYS, VIEWS } from "@garam/design/cowork/editor/keys";
import type { ViewType } from "@garam/design/cowork/port/model";
import { Chat } from "./chat/Chat";
import type { OfferViews } from "./cowork/CoworkPageScreen";
import { BotList } from "./bots/BotList";
import { BotProfile, ClusterProfile } from "./bots/BotProfile";
import { Skills } from "./skills/Skills";
import { type BotSkillsSource, SkillsLine } from "./skills/botSkills";
import { Inbox } from "./inbox/Inbox";
import { OrgBots } from "./bots/OrgBots";
import { OrgHome } from "./orgs/OrgHome";
import { OrgPeople } from "./orgs/OrgPeople";
import { Teams, type TeamsPart } from "./teams/Teams";
import { HeldFor } from "@garam/design/hooks/use-held";
import { InSettings } from "./settings/InSettings";
import { message } from "./lib/message";
import { useNames } from "./lib/names";
import { type Participant, Kind } from "./core/hub";
import { HubAvatar, LooksContext } from "./components/HubAvatar";
import { type CoworkNode, MEMORY, NodeType, TRASH } from "./core/coworkCore";
import { useDue } from "./cowork/CoworkItem";
import { administers, type Overview } from "./core/organization";
import { FirstBot } from "./bots/FirstBot";
import { NewBotCard } from "./bots/NewBotCard";
import {
  type Bot,
  type Core,
  type Listing,
  ListingState,
  type OpenedChat,
} from "./core/place";
import {
  NotAdmitted,
  PlaceStateContext,
  ServiceDown,
  Unsupported,
} from "./computer/PlaceState";
import {
  useHeldCount,
  useSeatCount,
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
import { ScreenIndicator } from "./bots/ScreenIndicator";
import { Shell } from "./menu/Shell";
import {
  MENU_WORDS,
  type MenuKey,
  menuOf,
  LOWER,
  NESTS,
  YOU,
} from "./menu/shellMenu";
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

import { useFormat, useLanguage, useT } from "./i18n";
import { LinkOpener } from "./lib/linkOpener";
import { ConnectorsOpener } from "./lib/connectorsOpener";
import { moveStored } from "./lib/stored";
import { Toast, type Undoable } from "./components/Toast";
import { MessageToasts } from "./chat/MessageToasts";
import { UpdateNotice } from "./computer/UpdateNotice";
import { UnsavedDialog } from "./computer/UnsavedDialog";
import type { SeatLink } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { useLinkOpening } from "./menu/useLinkOpening";
import { UpdatesProvider } from "./computer/updates";
import { answeredInTime } from "./core/tasks";
import { forgetReads } from "./lib/useRead";

// How long after one answer the list is asked for again.
const REFRESH_MS = 5_000;

// The dashboard where nothing else was chosen or kept.
const parseTeamsView = (stored: unknown): TeamsPart =>
  stored === "teams" ? "teams" : "dashboard";
// How often the page asks which organizations were not told who opened a
// registered bot.

interface State {
  // The last list read, kept while later reads fail.
  read?: { bots: Bot[]; at: number };
  // Why the daemon answers no list, as the latest read found it.
  blocked?: Listing;
  // Why the latest read failed.
  failure?: string;
  busy: boolean;
}

// A screen of the window: one a menu names, an organization's home,
// the Store, Settings, or the card a bot is made with, "first" where it
// is the PC's first.
type View = MenuKey | "home" | "store" | "settings" | "new" | "first";

// The screen a menu or a page opens: a menu's, an organization's home,
// the Store or Settings, and the organization it is of, which the
// person's own screens have none of.
interface Target {
  space: string;
  menu: MenuKey | "home" | "settings" | "store";
}

// Whether a screen is an organization's.
const ofOrganization = (menu: View | Target["menu"] | undefined) =>
  menu === "home" || LOWER.some((one) => one === menu);

// The window: the shell holding the column and the screen it names, or
// the sign-in.
export function App({ core }: { core: Core }) {
  return (
    <LinkOpener.Provider value={core.openLink}>
      <KeptNotices>
        <Toasts>
          <Screens core={core} />
        </Toasts>
      </KeptNotices>
    </LinkOpener.Provider>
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
  const { refresh: refreshLanguage, forget: forgetLanguage } = useLanguage();
  const t = useT();
  const format = useFormat();
  const due = useDue();
  const botNames = useNames(core);
  const { listBots, participants } = core;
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
  // The hub's participants as last read: null where they could not be,
  // absent until the core answers.
  const [hub, setHub] = useState<Participant[] | null>();
  const [section, setSection] = useHanded<SettingsSection>(
    "app.section",
    "profile",
  );
  const [open, setOpen] = useHanded<string>("app.bot");
  // The offer form of the organization's Bots is shown.
  const [offering, setOffering] = useHanded("app.offering", false);
  // The search of Settings' lines is open.
  const [settingsFinding, setSettingsFinding] = useState(false);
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
  // The chat a clicked notification opened, a new object each click.
  const [openedChat, setOpenedChat] = useState<OpenedChat>();
  // Whether the dialog a chat is started from is open.
  const [finding, setFinding] = useState(false);
  // Whether the Inbox shows a new message being written.
  const [composing, setComposing] = useHanded("app.composing", false);
  // Whether the list of the menu shown is folded out under its row.
  const [folded, setFolded] = useHanded("app.folded", false);
  // What the search asked Cowork and People to open.
  const [opening, setOpening] = useState<CoworkOpening>();
  const [member, setMember] = useState<{ id: string }>();
  const forgetMember = useCallback(() => setMember(undefined), []);
  const [undo, setUndo] = useState<Undoable>();
  const [undoFailure, setUndoFailure] = useState<{
    name: string;
    reason: string;
  }>();
  const [state, setState] = useState<State>({ busy: true });
  const [attempt, setAttempt] = useState(0);
  const retry = useCallback(() => setAttempt((n) => n + 1), []);
  // Absent until the core answers.
  const [signedIn, setSignedIn] = useState<boolean>();
  const [signingIn, setSigningIn] = useState(false);
  // The core waits for the browser, and another app would not.
  useBusyHands(signingIn);
  const [keyringLocked, setKeyringLocked] = useState(false);
  // The times the person tried to unlock it, after each of which it is
  // read again at once.
  const [unlockTried, setUnlockTried] = useState(0);
  const [accountFailure, setAccountFailure] = useState<AccountFailure>();
  // How this device was last disconnected, until the person signs in.
  const [disconnected, setDisconnected] = useState<"revoked" | "unreached">();
  // Who is signed in, absent until the core could read it.
  const [person, setPerson] = useState<Person>();
  const [personFailure, setPersonFailure] = useState<string>();
  // The times the person asked to read the account again.
  const [personAsked, setPersonAsked] = useState(0);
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
  // The organizations of the account and the one worked in, as the core
  // keeps them; absent until the core answers.
  const [overview, setOverview] = useState<Overview>();
  const readOrganizations = useCallback(
    () =>
      core.organizations().then(
        (answer) => setOverview(answer),
        () => setOverview(undefined),
      ),
    [core],
  );
  useEffect(() => {
    void readOrganizations();
  }, [readOrganizations, signedIn, keyringLocked]);
  // One made or left on garam.sh is read on coming back from there.
  useEffect(() => {
    const read = () => void readOrganizations();
    window.addEventListener("focus", read);
    return () => window.removeEventListener("focus", read);
  }, [readOrganizations]);
  // The keyring can be locked and unlocked outside the app at any time.
  useEffect(() => {
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    const read = () => {
      core
        .keyringLocked()
        // Unread is not said locked: the steps that need it answer.
        .catch(() => false)
        .then((locked) => {
          if (!current) return;
          setKeyringLocked(locked);
          next = setTimeout(read, REFRESH_MS);
        });
    };
    read();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [core, unlockTried]);
  const orgs = useMemo(() => overview?.joined ?? [], [overview]);
  const org = useMemo(
    () => orgs.find((one) => one.id === overview?.current),
    [orgs, overview?.current],
  );
  const orgId = org?.id;
  // The organization of the screens that are an organization's.
  // Settings is of the chosen one.
  const screenOrg =
    view === "settings" ? org : (orgs.find((one) => one.id === at) ?? org);
  const screenOrgId = screenOrg?.id;
  const waiting = useWaitingCount(core, orgId);
  // The names of the organizations joined.
  const orgNames = useMemo(
    () => new Map(orgs.map((one) => [one.id, one.name] as const)),
    [orgs],
  );
  // The signed-in person's role in the screen's organization, once the
  // core has said; a failure where it could not be read.
  const [role, setRole] = useState<{
    org: string;
    role: string;
    failure?: string;
  }>();
  const [roleAsked, setRoleAsked] = useState(0);
  useEffect(() => {
    if (!screenOrgId) return;
    let current = true;
    answeredInTime(core.organizationRole(screenOrgId)).then(
      (answer) => current && setRole({ org: screenOrgId, role: answer }),
      (error: unknown) =>
        current &&
        setRole({ org: screenOrgId, role: "", failure: message(error, t) }),
    );
    return () => {
      current = false;
    };
  }, [core, screenOrgId, roleAsked, t]);
  const admin = role?.org === screenOrgId && administers(role?.role);
  // With no organization there is nothing of one to be on.
  const shown = ofOrganization(view) && !screenOrg ? "bots" : view;
  useEffect(() => {
    if (shown !== "inbox") setReviewing(false);
  }, [shown]);
  const [yoursPartial, setYoursPartial] = useState(false);
  const yours = useYoursCount(core.tasks, shown, setYoursPartial);
  const held = useHeldCount(core, shown);
  const seatsAsking = useSeatCount(
    signedIn ? core : undefined,
    shown,
    orgs.map((one) => one.id).join(" "),
    person?.id,
  );
  const { count: unread, read: unreadChats } = useUnreadChats(
    core,
    shown,
    orgs.map((one) => one.id).join(" "),
  );

  useEffect(() => {
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    const read = () => {
      setState((state) => ({ ...state, busy: true }));
      listBots()
        .then(
          (listing) =>
            current &&
            setState(
              listing.state === "read"
                ? {
                    read: { bots: listing.bots ?? [], at: Date.now() },
                    busy: false,
                  }
                : { blocked: listing, busy: false },
            ),
          (error: unknown) =>
            current &&
            setState((state) => ({
              ...state,
              blocked: undefined,
              failure: message(error, t),
              busy: false,
            })),
        )
        .finally(() => {
          if (current) next = setTimeout(read, REFRESH_MS);
        });
    };
    read();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [listBots, attempt]);

  // Read again on each change of screen and after a bot changes, for
  // the looks the screens draw.
  useEffect(() => {
    let current = true;
    participants().then(
      (all) => current && setHub(all),
      () => current && setHub((old) => old ?? null),
    );
    return () => {
      current = false;
    };
  }, [participants, view, open, attempt]);
  const looks = useMemo(
    () =>
      new Map(
        hub
          ?.filter((one) => one.kind === Kind.KindBot)
          .map((one) => [one.id, one.look]),
      ),
    [hub],
  );
  // The app opens on the chats where there is a bot (ADR-0430), and on
  // making the first bot where there is none. Until the daemon answers,
  // its own screen says why.
  useEffect(() => {
    if (view !== undefined || hub === undefined) return;
    if (!state.read) {
      // A PC whose service is off and whose hub knows no bot has not
      // made one yet: its first screen starts the service itself
      // (ADR-0364, S10·1).
      if (state.blocked?.state === "down" && hub && !looks.size)
        setView("first");
      return;
    }
    if (state.read.bots.length || looks.size) {
      setAt(org?.id);
      setView("chat");
    }
    // Unread participants leave no telling that there is no bot.
    else setView(hub ? "first" : "bots");
  }, [view, state.read, state.blocked, hub, looks, org]);

  useEffect(() => {
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    // A locked keyring fails this until it is unlocked, and reading it
    // shows no prompt.
    const read = () => {
      core.signedIn().then(
        (answer) => {
          if (!current) return;
          setSignedIn(answer);
          setAccountFailure(undefined);
        },
        (error: unknown) => {
          if (!current) return;
          setAccountFailure({
            word: "shell.readSignInFailed",
            reason: message(error, t),
          });
          next = setTimeout(read, REFRESH_MS);
        },
      );
    };
    read();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [core]);
  useEffect(() => {
    if (!signedIn) return;
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    const read = () => {
      core.me().then(
        (answer) => {
          if (!current) return;
          setPerson(answer);
          setPersonFailure(undefined);
        },
        (error: unknown) => {
          if (!current) return;
          setPersonFailure(message(error, t));
          next = setTimeout(read, REFRESH_MS);
        },
      );
    };
    read();
    return () => {
      current = false;
      clearTimeout(next);
      setPerson(undefined);
      setPersonFailure(undefined);
    };
  }, [core, signedIn, personAsked]);

  // No account is signed in, so none's language is this PC's.
  useEffect(() => {
    if (signedIn !== false) return;
    forgetLanguage();
    forgetReads();
  }, [signedIn, forgetLanguage]);
  const signedInNow = () => {
    setSigningIn(false);
    setSignedIn(true);
    // Another account may have signed in with no sign-out, which leaves
    // nothing else here changed.
    void readOrganizations();
    forgetReads();
    setDisconnected(undefined);
    setAccountFailure(undefined);
    // The language this account chose, which may be another than this
    // PC last kept.
    refreshLanguage();
  };
  // The layout and stars kept under the old name follow the new one.
  const rename = async (name: string) => {
    const kept = await core.rename(name);
    if (person) {
      moveStored(`user:${person.name}`, `user:${kept}`);
      setPerson({ ...person, name: kept });
    }
  };
  // Signing out writes what the organizations' Cowork still holds, and
  // asks where it cannot: what is left is the account's and goes with it.
  const [parting, setParting] = useState<{
    written: Written[];
    end: () => void;
  }>();
  const part = async (end: () => void) => {
    if (await keepCowork(core, person?.id, true)) {
      setParting(undefined);
      return end();
    }
    setParting({ written: strandedCowork(core, person?.id, true), end });
  };
  const signOut = () => void part(endSession);
  const endSession = () => {
    setAccountFailure(undefined);
    core.signOut().then(
      () => {
        dropCowork(core);
        setSignedIn(false);
      },
      (error: unknown) => {
        setAccountFailure({
          word: "shell.signOutFailed",
          reason: message(error, t),
        });
      },
    );
  };

  const disconnect = () => void part(endDevice);
  const endDevice = () => {
    setAccountFailure(undefined);
    core.disconnectDevice().then(
      ({ revoked }) => {
        dropCowork(core);
        setDisconnected(revoked ? "revoked" : "unreached");
        setSignedIn(false);
      },
      (error: unknown) => {
        setAccountFailure({
          word: "shell.disconnectFailed",
          reason: message(error, t),
        });
      },
    );
  };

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
      setMember(undefined);
      setComposing(false);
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
  // that is the person's, and does nothing else (ADR-0426). It waits out a sign-in and the making of a bot, the
  // first one included.
  const [linked, setLinked] = useState<SeatLink>();
  // Set where the Inbox is opened for the applications to review.
  const [reviewing, setReviewing] = useHanded("app.reviewing", false);
  const review = () => {
    setReviewing(true);
    setView("inbox");
  };
  useLinkOpening(
    core,
    signingIn || view === "new" || shown === "first",
    (link) => {
      moved();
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
      setMember(undefined);
      setView(to);
      then?.();
    });
  const newBot = () => go("new");
  // Opens the chat with a bot, the one place a bot is talked to
  // (ADR-0365).
  const chatWith = (bot: string, work?: string) =>
    go("chat", () => setOpenedChat({ participant: bot, message: "", work }));
  // A bot just made opens in its chat.
  const created = (bot: Participant) => {
    setHub((all) => [...(all ?? []), bot]);
    retry();
    chatWith(bot.id);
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
      passing.current = asked;
    });
  // Settings is of the chosen organization, so another one is chosen and
  // read before its members open.
  const manageMembers = async (id: string) => {
    if (id !== org?.id) {
      try {
        await core.chooseOrganization(id);
      } catch (error) {
        setAccountFailure({
          word: "shell.switchOrgFailed",
          reason: message(error, t),
        });
        return;
      }
      await readOrganizations();
    }
    enter(screenOf("settings"), { drill: true, section: "members" });
  };
  const openAccounts = () =>
    enter(screenOf("settings"), { drill: true, section: "ai" });
  const openConnectors = () =>
    enter(screenOf("settings"), { drill: true, section: "connectors" });
  // Inside the chosen organization's Cowork the menu is Cowork's own
  // (ADR-0423), and its way back leads where it was entered from.
  const coworkMenu = active === "cowork" && !signingIn && screenOrgId === orgId;
  // Settings replaces the menu with its own in the same way.
  const settingsMenu = shown === "settings" && !signingIn;
  type Left = { to: Target; drill: boolean };
  const beforeCowork = useRef<Left>(undefined);
  const beforeSettings = useRef<Left>(undefined);
  // Another organization chosen forgets where Cowork was entered from,
  // so its way back leads where a window just opened leads it.
  useEffect(() => {
    beforeCowork.current = undefined;
  }, [orgId]);
  useEffect(() => {
    if (!active || active === "settings" || signingIn) return;
    if (ofOrganization(active) && screenOrgId !== orgId) return;
    const left = { to: screenOf(active), drill: !folded };
    beforeSettings.current = left;
    if (active !== "cowork") beforeCowork.current = left;
  });
  const goBack = (last: Left | undefined) => {
    // A screen of an organization no longer chosen gives way to the
    // chosen one's chat.
    if (last && (last.to.space === YOU || last.to.space === orgId))
      enter(last.to, { drill: last.drill });
    else enter(screenOf("chat", orgId));
  };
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
  const menus = menuOf(!!org);
  // The search was asked for Cowork's pages and files alone.
  const [pagesOnly, setPagesOnly] = useState(false);
  useShortcuts({
    k: () => {
      setPagesOnly(false);
      setCommandsOpen((now) => !now);
    },
  });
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
  // The chosen organization's Cowork, from its row in the menu.
  const askOrgCowork = (ask: "folder" | "trash") => {
    if (!orgId) return;
    enter(coworkOf(orgId));
    setOpening({ ask });
  };
  // What the search finds besides the menus: the space's pages and,
  // in an organization, its people, read as the search opens.
  // Each is kept with whose it is, so another's is never shown.
  const [pagesFound, setPagesFound] = useState<{
    of: string;
    pages: { id: string; name: string; above: string }[];
  }>();
  const [peopleFound, setPeopleFound] = useState<{
    of: string;
    people: { id: string; name: string }[];
  }>();
  // The person's own schedules and to-dos, which no screen lists.
  const [mineFound, setMineFound] = useState<{
    of: string;
    schedule: CoworkNode[];
    todos: CoworkNode[];
  }>();
  useEffect(() => {
    if (!commandsOpen) return;
    let current = true;
    const space = core.coworkSpace(coworkAt);
    void Promise.all([
      space.mySchedule().catch(() => []),
      space.myTodos().catch(() => []),
    ]).then(
      ([schedule, todos]) =>
        current && setMineFound({ of: coworkAt, schedule, todos }),
    );
    void core
      .coworkSpace(coworkAt)
      .tree()
      .then(
        (nodes) =>
          nodes
            .filter(
              (n) =>
                !n.path.startsWith(`${TRASH}/`) &&
                !n.path.startsWith(`${MEMORY}/`),
            )
            .map((n) => ({
              id: n.id,
              name: n.name,
              above: n.path.split("/").slice(0, -1).join(" / "),
            })),
        () => [],
      )
      .then((pages) => current && setPagesFound({ of: coworkAt, pages }));
    if (orgId) {
      void core
        .members(orgId)
        .then(
          (all) =>
            (all ?? []).map((one) => ({
              id: one.id,
              name: one.name || one.id,
            })),
          () => [],
        )
        .then((people) => current && setPeopleFound({ of: orgId, people }));
    }
    return () => {
      current = false;
    };
  }, [commandsOpen, core, coworkAt, orgId]);
  const found = {
    pages: pagesFound?.of === coworkAt ? pagesFound.pages : [],
    people: peopleFound && peopleFound.of === orgId ? peopleFound.people : [],
  };
  const mine = mineFound?.of === coworkAt ? mineFound : undefined;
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
            hour: "2-digit",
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
      key: `page:${page.id}`,
      label: page.name,
      group: "pages",
      icon: <FileTextIcon />,
      // In Cowork a page is told apart by the one above it.
      where: inCowork ? page.above : wordOf(coworkOf(coworkAt).menu),
      run: () => {
        enter(coworkOf(coworkAt));
        setOpening({ id: page.id });
      },
    })),
    ...(inCowork && showView ? VIEWS : []).map((view, i): Command => ({
      key: `view:${view}`,
      label: t("commands.viewAs", { view: t(`cowork.ui.view.${view}`) }),
      group: "view",
      icon: <ZapIcon />,
      keys: VIEW_KEYS[i],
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
    ...settingsScreens(org, role?.org === orgId ? role : undefined).map(
      (to): Command => ({
        key: `settings:${to}`,
        label: t(SECTION_WORDS[to]),
        group: "settings",
        icon: <SettingsIcon />,
        where: t("shell.settings"),
        run: () => enter(screenOf("settings"), { drill: true, section: to }),
      }),
    ),
    ...menus.map((menu): Command => {
      const Icon = MENU_ICONS[menu];
      return {
        key: `go:${menu}`,
        label: wordOf(menu),
        group: "go",
        icon: <Icon />,
        run: () => enter(screenOf(menu, orgId)),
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
                  // A screen of another organization than the menu's
                  // keeps its list beside itself.
                  nests={
                    coworkMenu ||
                    settingsMenu ||
                    (!!active &&
                      NESTS.has(active as MenuKey) &&
                      (!ofOrganization(active) || screenOrgId === orgId))
                  }
                  column={
                    <SpaceMenu
                      orgs={orgs}
                      org={org}
                      // The screen shown stays; the organization's home
                      // opens from its name.
                      choose={(id) =>
                        leave(
                          () =>
                            void core
                              .chooseOrganization(id)
                              .then(readOrganizations, readOrganizations),
                        )
                      }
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
                          : active
                      }
                      open={!folded}
                      fold={(out) => setFolded(!out)}
                      pick={(menu) => enter(screenOf(menu, orgId))}
                      waiting={org ? waiting : 0}
                      yours={yours + held + seatsAsking}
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
                      coworkMore={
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
                            <DropdownMenuItem
                              onSelect={() => askOrgCowork("folder")}
                            >
                              {t("cowork.ui.newFolder")}
                            </DropdownMenuItem>
                            <DropdownMenuItem
                              onSelect={() => askOrgCowork("trash")}
                            >
                              {t("cowork.trash")}
                            </DropdownMenuItem>
                          </DropdownMenuContent>
                        </DropdownMenu>
                      }
                      account={
                        <>
                          {keyringLocked && (
                            <KeyringNotice
                              core={core}
                              done={() => setUnlockTried((n) => n + 1)}
                            />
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
                      newChat={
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
                      }
                      action={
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
                              <DropdownMenuContent
                                align="start"
                                className="w-auto"
                              >
                                <DropdownMenuItem
                                  onSelect={() => askCowork("folder")}
                                >
                                  {t("cowork.ui.newFolder")}
                                </DropdownMenuItem>
                                <DropdownMenuItem
                                  onSelect={() => askCowork("home")}
                                >
                                  {t("cowork.home")}
                                </DropdownMenuItem>
                                <DropdownMenuItem
                                  onSelect={() => askCowork("trash")}
                                >
                                  {t("cowork.trash")}
                                </DropdownMenuItem>
                              </DropdownMenuContent>
                            </DropdownMenu>
                          </>
                        ) : (
                          active === "teams" &&
                          teamsPart === "bots" && (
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
                        )
                      }
                    />
                  }
                  banner={<ScreenIndicator core={core} />}
                >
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
                      done={signedInNow}
                      back={() => setSigningIn(false)}
                    />
                  ) : shown === "first" ? (
                    <FirstBot core={core} created={created} />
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
                      finding={finding}
                      setFinding={setFinding}
                      opened={openedChat}
                      newBot={newBot}
                      signInToClaude={openAccounts}
                      organizations={orgs}
                      cowork={core}
                      account={person?.id}
                      openCowork={openCowork}
                      openLink={core.openLink}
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
                    <Inbox
                      core={core}
                      // Signed out, there is no organization mail to
                      // read.
                      orgMail={signedIn ? orgMailCore.list : undefined}
                      olderOrgMail={signedIn ? orgMailCore.older : undefined}
                      orgMailOf={signedIn ? orgMailCore.ofOrg : undefined}
                      seats={signedIn ? core : undefined}
                      keeper={signedIn ? core : undefined}
                      organizations={orgNames}
                      registrations={core.registrations}
                      cowork={core}
                      account={person?.id}
                      // Held until it is known who is signed in and which
                      // organizations were joined, which the request
                      // is matched against.
                      linked={person && overview ? linked : undefined}
                      review={reviewing}
                      onLinked={(link) =>
                        setLinked((held) => (held === link ? undefined : held))
                      }
                      openLink={core.openLink}
                      openCowork={openCowork}
                      newBot={newBot}
                      openAccounts={openAccounts}
                      composing={composing}
                      setComposing={setComposing}
                      openChat={(participant, message) => {
                        go("chat");
                        setOpenedChat({ participant, message });
                      }}
                    />
                  ) : shown === "cowork" || shown === "documents" ? (
                    <Cowork
                      key={coworkAt}
                      core={core}
                      space={coworkAt}
                      inMenu={coworkMenu}
                      title={
                        coworkAt === YOU
                          ? wordOf("documents")
                          : orgName(coworkAt)
                      }
                      canvasImages={
                        coworkAt === YOU
                          ? (id) => canvasImagesOf(core, id)
                          : undefined
                      }
                      opening={opening}
                      openLink={core.openLink}
                      offerViews={offerViews}
                      offerCommands={offerCommands}
                      account={person?.id}
                      accountFailure={
                        personFailure && t("shell.readPersonFailed")
                      }
                      readAccount={() => setPersonAsked((n) => n + 1)}
                    />
                  ) : shown === "skills" && core.library ? (
                    <Skills
                      library={core.library}
                      skills={core.skills}
                      account={person?.id}
                    />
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
                  ) : shown === "teams" && screenOrg ? (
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
                          manage={() => void manageMembers(screenOrg.id)}
                          changed={readOrganizations}
                          opened={member}
                          onOpened={forgetMember}
                          chat={chatWith}
                        />
                      )}
                    </Teams>
                  ) : shown === "store" ? (
                    <Store core={core} />
                  ) : shown === "settings" ? (
                    <Settings
                      core={core}
                      section={section}
                      show={showSection}
                      org={org}
                      role={role?.org === orgId ? role : undefined}
                      retry={() => {
                        setRole(undefined);
                        setRoleAsked((n) => n + 1);
                      }}
                      finding={settingsFinding}
                      setFinding={setSettingsFinding}
                      openPage={openCowork}
                      overview={overview}
                      changed={readOrganizations}
                      account={{
                        signedIn,
                        person,
                        signIn: () => setSigningIn(true),
                        signOut,
                        disconnect,
                        disconnected,
                        rename,
                        deleteAccount: async () =>
                          core.openLink((await core.web()) + DELETE_ACCOUNT),
                      }}
                    />
                  ) : shown === undefined && state.read ? (
                    <Loading />
                  ) : (
                    <Content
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
                    />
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
                    open={chatWith}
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
              </UpdatesProvider>
            </AccountsProvider>
          </HeldFor>
        </PlaceStateContext.Provider>
      </LooksContext.Provider>
    </StarsContext.Provider>
  );
  return (
    <ConnectorsOpener.Provider value={openConnectors}>
      {screens}
    </ConnectorsOpener.Provider>
  );
}

function Content({
  state: { read, blocked, failure, busy },
  retry,
  core,
  open,
  setOpen,
  paused,
  admitAsked,
  newBot,
  chat,
  skills,
}: {
  skills?: BotSkillsSource;
  state: State;
  retry: () => void;
  core: Core;
  open?: string;
  setOpen: (name?: string) => void;
  paused: (done: Undoable) => void;
  admitAsked: { current: boolean };
  newBot: () => void;
  chat: (bot: string, work?: string) => void;
}) {
  const t = useT();
  if (blocked) {
    const again = { retry, busy, detail: blocked.detail };
    if (blocked.state === "down") return <ServiceDown {...again} core={core} />;
    if (blocked.state === "notAdmitted")
      return (
        <NotAdmitted
          {...again}
          core={core}
          user={blocked.user}
          asked={admitAsked}
        />
      );
    return <Unsupported {...again} daemonOlder={blocked.daemonOlder} />;
  }
  if (!read) {
    if (!failure) return <Loading />;
    return (
      <div className="flex flex-col items-start gap-3 pt-8">
        <h1 className="screen-title">{t("shell.checkFailedTitle")}</h1>
        <p role="alert" className="text-sm text-muted-foreground">
          {failure}
        </p>
        <Button onClick={retry} disabled={busy}>
          {busy ? t("shell.checking") : t("shell.tryAgain")}
        </Button>
      </div>
    );
  }
  return (
    <>
      {failure && (
        <p role="alert" className="px-6 pt-3 text-xs text-danger">
          {t("shell.checkFailedNow", { reason: failure })}
        </p>
      )}
      <BotList
        core={core}
        bots={read.bots}
        selected={open}
        open={setOpen}
        newBot={newBot}
        changed={retry}
        paused={paused}
        chat={chat}
        skills={skills}
      />
    </>
  );
}

function Loading() {
  const t = useT();
  return (
    <div role="status" aria-busy className="flex flex-col gap-4 pt-2">
      <span className="sr-only">{t("shell.checkingBots")}</span>
      <div className="flex items-center gap-4">
        <Skeleton className="size-11 rounded-full" />
        <Skeleton className="h-8 w-64" />
      </div>
      <Skeleton className="h-16 rounded-xl" />
      <Skeleton className="h-16 rounded-xl" />
    </div>
  );
}
