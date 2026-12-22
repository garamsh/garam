import { orgMailCore } from "./orgMail";
import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import {
  CalendarIcon,
  CommandIcon,
  FilePlusIcon,
  HouseIcon,
  FileTextIcon,
  MessagesSquareIcon,
  MoreHorizontalIcon,
  PencilIcon,
  PenToolIcon,
  PlusIcon,
  SettingsIcon,
  Trash2Icon,
  UserIcon,
} from "lucide-react";
import { Skeleton } from "@garam/design/ui/skeleton";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import type { Person } from "./account";
import { AccountMenu } from "./AccountMenu";
import { KeyringNotice } from "./KeyringNotice";
import {
  Cowork,
  type CoworkOpening,
  dropCowork,
  keepCowork,
  strandedCowork,
  type Written,
} from "./Cowork";
import { Chat } from "./Chat";
import { ClaudeLogin } from "./ClaudeLogin";
import { BotList } from "./BotList";
import { BotProfile, ClusterProfile } from "./BotProfile";
import { Inbox } from "./Inbox";
import {
  ADMIN_SECTIONS,
  OrgAdmin,
  SECTIONS as ADMIN_WORDS,
  type AdminSection,
} from "./OrgAdmin";
import { OrgBots } from "./OrgBots";
import { OrgHome } from "./OrgHome";
import { OrgPeople } from "./OrgPeople";
import { message } from "./message";
import { type Participant, Kind } from "./hub";
import { HubAvatar, LooksContext } from "./HubAvatar";
import { MEMORY, NodeType, TRASH } from "./cowork";
import { administers, type Overview } from "./organization";
import { FirstBot } from "./FirstBot";
import { NewBotCard } from "./NewBotCard";
import {
  type AccessTrouble,
  type Bot,
  type Core,
  type Listing,
  ListingState,
  type OpenedChat,
} from "./place";
import {
  NotAdmitted,
  PlaceStateContext,
  ServiceDown,
  Unsupported,
} from "./PlaceState";
import { OProducts } from "./OProducts";
import { useHeldCount, useWaitingCount, useYoursCount } from "./waiting";
import {
  SECTIONS as SETTINGS_WORDS,
  Settings,
  type SettingsSection,
} from "./Settings";
import { ScreenIndicator } from "./ScreenIndicator";
import { Shell } from "./Shell";
import { MENU_WORDS, type MenuKey, menuOf, NESTS, YOU } from "./shellMenu";
import { canvasImagesOf } from "./canvasImages";
import { MENU_ICONS, SpaceMenu } from "./SpaceMenu";
import { type Command, Commands } from "./Commands";
import { useShortcuts } from "./shortcuts";
import { CLOSE_TAB, NEW_TAB, type Tab, TabBar } from "./TabBar";
import { SignIn } from "./SignIn";
import { Store } from "./Store";
import { StarsContext, useStoredStars } from "./stars";

import { useLanguage, useT } from "./i18n";
import { LinkOpener } from "./linkOpener";
import { moveStored } from "./stored";
import { Toast, type Undoable } from "./Toast";
import { UpdateNotice } from "./UpdateNotice";
import { UnsavedDialog } from "./UnsavedDialog";
import { UpdatesProvider } from "./updates";
import { waitsForModel } from "./state";

// How long after one answer the list is asked for again.
const REFRESH_MS = 5_000;
// How often the page asks which organizations were not told who opened a
// registered bot.
const ACCESS_TROUBLE_EVERY = 30_000;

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
// Settings, or the card a bot is made with, "first" where it is the
// PC's first.
type Screen =
  "chat" | "cowork" | "bots" | "inbox" | "store" | "people" | "admin" | "home";
type View = Screen | "settings" | "new" | "first";

// A screen kept open in the tab bar: a menu of a space, its home, or
// Settings.
interface OpenTab {
  space: string;
  menu: MenuKey | "home" | "settings" | "store";
}
// The Store is no organization's: one tab whatever space is shown.
const tabKey = ({ space, menu }: OpenTab) =>
  menu === "store" ? menu : `${space}|${menu}`;

// The window: the shell holding the column and the screen it names, or
// the sign-in.
export function App({ core }: { core: Core }) {
  return (
    <LinkOpener.Provider value={core.openLink}>
      <Screens core={core} />
    </LinkOpener.Provider>
  );
}

function Screens({ core }: { core: Core }) {
  const { refresh: refreshLanguage, forget: forgetLanguage } = useLanguage();
  const t = useT();
  const { listBots, participants } = core;
  // Absent until the first reads say which screen to open on.
  const [view, setViewState] = useState<View>();
  // The view last asked for, set as it is asked: a screen that tells
  // something late reads whether it is still the one asked for, ahead
  // of the render that shows another.
  const askedView = useRef<View>(undefined);
  const setView = useCallback((to: View) => {
    askedView.current = to;
    setViewState(to);
  }, []);
  // The hub's participants as last read: null where they could not be,
  // absent until the core answers.
  const [hub, setHub] = useState<Participant[] | null>();
  const [section, setSection] = useState<SettingsSection>("profile");
  const [open, setOpen] = useState<string>();
  // The offer form of the organization's Bots is shown.
  const [offering, setOffering] = useState(false);
  const [adminSection, setAdminSection] = useState<AdminSection>("overview");
  // The chat a clicked notification opened, a new object each click.
  const [openedChat, setOpenedChat] = useState<OpenedChat>();
  // The Store, as the column's foot opens it, is the screen of the
  // products.
  const [inStore, setInStore] = useState(false);
  // Whether the Chat list is finding someone to start a chat with.
  const [finding, setFinding] = useState(false);
  // Whether the Inbox shows a new message being written.
  const [composing, setComposing] = useState(false);
  // Whether the list of the menu shown is folded out under its row.
  const [folded, setFolded] = useState(false);
  // What the search asked Cowork and People to open.
  const [opening, setOpening] = useState<CoworkOpening>();
  const [member, setMember] = useState<{ id: string }>();
  // The screens kept open in the tab bar, besides the one shown.
  const [tabs, setTabs] = useState<OpenTab[]>([]);
  const [undo, setUndo] = useState<Undoable>();
  const [undoFailure, setUndoFailure] = useState<string>();
  // The organization a personal bot just opened a registered bot of.
  const [accessed, setAccessed] = useState<string>();
  const [troubles, setTroubles] = useState<AccessTrouble[]>([]);
  const [registrationEnded, setRegistrationEnded] = useState<{
    organization: string;
    name: string;
  }>();
  const [state, setState] = useState<State>({ busy: true });
  const [attempt, setAttempt] = useState(0);
  const retry = useCallback(() => setAttempt((n) => n + 1), []);
  // Absent until the core answers.
  const [signedIn, setSignedIn] = useState<boolean>();
  const [signingIn, setSigningIn] = useState(false);
  const [keyringLocked, setKeyringLocked] = useState(false);
  // The times the person tried to unlock it, after each of which it is
  // read again at once.
  const [unlockTried, setUnlockTried] = useState(0);
  const [accountFailure, setAccountFailure] = useState<string>();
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
  const user =
    signedIn === false
      ? "local"
      : signedIn && person
        ? `user:${person.name}`
        : undefined;
  const stars = useStoredStars(user && `${user}:stars`);
  // The organizations this PC joined and the one it works in, as the
  // core keeps them; absent until the core answers.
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
  // The space shown: the person's own, or the organization's id.
  const space = org?.id ?? YOU;
  const orgId = org?.id;
  const waiting = useWaitingCount(core, orgId);
  // What the screens of the organization's space show of it: the names
  // of the organizations joined, and the bots it chats with.
  const orgNames = useMemo(
    () => new Map(orgs.map((one) => [one.id, one.name] as const)),
    [orgs],
  );
  const orgChat = useMemo(
    () =>
      org && {
        id: org.id,
        name: org.name,
        bots: new Set((org.registered ?? []).filter((one) => one !== "")),
      },
    [org],
  );
  // The signed-in person's role in the organization, once the core has
  // said.
  const [role, setRole] = useState<{ org: string; role: string }>();
  useEffect(() => {
    if (!orgId) return;
    let current = true;
    core.organizationRole(orgId).then(
      (answer) => current && setRole({ org: orgId, role: answer }),
      () => current && setRole({ org: orgId, role: "" }),
    );
    return () => {
      current = false;
    };
  }, [core, orgId]);
  const admin = role?.org === orgId && administers(role?.role);
  // With no organization there is nothing of one to be on, but the Store
  // is the person's own.
  const shown =
    view === "store" && !org && !inStore
      ? "bots"
      : (view === "people" || view === "admin" || view === "home") && !org
        ? "bots"
        : view === "admin" && !admin
          ? "people"
          : view;
  const yours = useYoursCount(core.tasks, shown);
  const held = useHeldCount(core, shown);
  const joined = overview?.joined?.find((one) => one.id === org?.id);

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
  // The app opens on the chats where there is a bot, or on an
  // organization's home, and on making the
  // first bot where there is none. Until the daemon answers, its own
  // screen says why.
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
    if (state.read.bots.length || looks.size) setView(org ? "home" : "chat");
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
          setAccountFailure(
            t("shell.readSignInFailed", { reason: message(error, t) }),
          );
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
          setPersonFailure(
            t("shell.readPersonFailed", { reason: message(error, t) }),
          );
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
    if (signedIn === false) forgetLanguage();
  }, [signedIn, forgetLanguage]);
  const signedInNow = () => {
    setSigningIn(false);
    setSignedIn(true);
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
        setAccountFailure(
          t("shell.signOutFailed", { reason: message(error, t) }),
        );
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
        setAccountFailure(
          t("shell.disconnectFailed", { reason: message(error, t) }),
        );
      },
    );
  };

  const { onOpenBot } = core;
  useEffect(
    () =>
      onOpenBot((name) => {
        setView("bots");
        setOpen(name);
      }),
    [onOpenBot],
  );
  const { onAccessNotice } = core;
  useEffect(
    () => onAccessNotice((organization) => setAccessed(organization)),
    [onAccessNotice],
  );
  const { accessTrouble } = core;
  useEffect(() => {
    let live = true;
    const read = () =>
      void accessTrouble().then(
        (found) => live && setTroubles(found),
        () => {},
      );
    read();
    const every = setInterval(read, ACCESS_TROUBLE_EVERY);
    return () => {
      live = false;
      clearInterval(every);
    };
  }, [accessTrouble]);
  const { onRegistrationEnded } = core;
  useEffect(
    () => onRegistrationEnded((ended) => setRegistrationEnded(ended)),
    [onRegistrationEnded],
  );
  const { onOpenChat } = core;
  useEffect(
    () =>
      onOpenChat((chat) => {
        setSigningIn(false);
        setView("chat");
        setOpenedChat({ ...chat });
      }),
    [onOpenChat],
  );

  // Leaving for another screen forgets what a click or the search had
  // opened.
  const go = (to: View) => {
    setSigningIn(false);
    setOpenedChat(undefined);
    setOpening(undefined);
    setMember(undefined);
    setInStore(false);
    setView(to);
  };
  const newBot = () => go("new");
  // Opens the chat with a bot, the one place a bot is talked to
  // (ADR-0365).
  const chatWith = (bot: string) => {
    go("chat");
    setOpenedChat({ participant: bot, message: "" });
  };
  // A bot just made opens in its chat.
  const created = (bot: Participant) => {
    setHub((all) => [...(all ?? []), bot]);
    retry();
    go("chat");
    setOpenedChat({ participant: bot.id, message: "" });
  };
  const showSection = (to: SettingsSection) => {
    go("settings");
    setSection(to);
  };

  // The menu the screen shown is of; absent until the first reads say
  // which screen to open on.
  const active: OpenTab["menu"] | undefined =
    shown === undefined
      ? undefined
      : shown === "settings"
        ? "settings"
        : shown === "store"
          ? inStore
            ? "store"
            : "products"
          : shown === "new" || shown === "first"
            ? "bots"
            : shown;
  const shownTab = active && { space, menu: active };
  const openTabs =
    shownTab && !tabs.some((tab) => tabKey(tab) === tabKey(shownTab))
      ? [...tabs, shownTab]
      : tabs;
  const spaceName = (id: string) =>
    id === YOU
      ? t("shell.you")
      : (orgs.find((one) => one.id === id)?.name ?? "");
  const youInitial = [...(person?.name ?? t("shell.you"))][0] ?? "";
  const wordOf = (menu: OpenTab["menu"]) =>
    t(
      menu === "settings"
        ? "shell.settings"
        : menu === "store"
          ? "menu.store"
          : menu === "home"
            ? "orgHome.title"
            : MENU_WORDS[menu],
    );

  // Opens a screen in the space it is of, switching to the space first.
  // A screen already in a tab is shown there; any other takes the place
  // of the tab shown, or a tab of its own where newTab asks for one.
  // The menu's list then folds out under its row where drill asks.
  const enter = (
    to: OpenTab,
    how: {
      drill: boolean;
      section?: SettingsSection;
      newTab?: boolean;
      // The page the screen opens on.
      opening?: CoworkOpening;
    } = { drill: true },
    kept = openTabs,
  ) => {
    const here = kept.findIndex(
      (tab) => shownTab !== undefined && tabKey(tab) === tabKey(shownTab),
    );
    setTabs(
      kept.some((tab) => tabKey(tab) === tabKey(to))
        ? kept
        : how.newTab || here < 0
          ? [...kept, to]
          : kept.map((tab, at) => (at === here ? to : tab)),
    );
    const open = () => {
      setFolded(!how.drill);
      if (to.menu === "settings") showSection(how.section ?? "profile");
      else if (to.menu === "store") {
        go("store");
        setInStore(true);
      } else go(to.menu === "products" ? "store" : to.menu);
      if (how.opening) setOpening(how.opening);
    };
    // The Store is nobody's space, so opening it leaves the space as is.
    const at = to.menu === "store" ? space : to.space;
    if (at === space) open();
    else
      core
        .chooseOrganization(at)
        .then(readOrganizations, readOrganizations)
        .then(open);
  };
  // A task's page is read in its space's Cowork.
  const openCowork = (at: string, page: string, comment?: string) =>
    enter(
      { space: at, menu: "cowork" },
      { drill: true, opening: { id: page, comment } },
    );
  const closeTab = (key: string) => {
    const left = openTabs.filter((tab) => tabKey(tab) !== key);
    setTabs(left);
    if (shownTab && tabKey(shownTab) === key) {
      const next =
        left[
          Math.min(
            openTabs.findIndex((tab) => tabKey(tab) === key),
            left.length - 1,
          )
        ];
      if (next) enter(next, { drill: true }, left);
    }
  };
  // Ctrl+T shows the screens a tab can be opened on, Ctrl+W closes the
  // tab shown unless it is the last, and Ctrl+K lists these and the
  // screens.
  const [newOpen, setNewOpen] = useState(false);
  const [commandsOpen, setCommandsOpen] = useState(false);
  const menus = menuOf(space, admin);
  const more = menus.filter(
    (menu) => !openTabs.some((tab) => tabKey(tab) === tabKey({ space, menu })),
  );
  const shownKey = shownTab && tabKey(shownTab);
  const closeShown = () => {
    if (shownKey && openTabs.length > 1) closeTab(shownKey);
  };
  const newTab = () => {
    if (more.length > 0) setNewOpen(true);
  };
  useShortcuts({
    t: newTab,
    w: closeShown,
    k: () => setCommandsOpen((now) => !now),
  });
  // Shows Cowork and has it do one thing of its own.
  const askCowork = (ask: Extract<CoworkOpening, { ask: unknown }>["ask"]) => {
    enter({ space, menu: "cowork" }, { drill: true });
    setOpening({ ask });
  };
  // What the search finds besides the menus: the space's pages and,
  // in an organization, its people, read as the search opens.
  const [found, setFound] = useState<{
    pages: { id: string; name: string; above: string }[];
    people: { id: string; name: string }[];
  }>({ pages: [], people: [] });
  useEffect(() => {
    if (!commandsOpen) return;
    let current = true;
    const pages = core
      .coworkSpace(space)
      .tree()
      .then(
        (nodes) =>
          nodes
            .filter(
              (n) =>
                n.type !== NodeType.NodeDrawer &&
                !n.path.startsWith(`${TRASH}/`) &&
                !n.path.startsWith(`${MEMORY}/`),
            )
            .map((n) => ({
              id: n.id,
              name: n.name,
              above: n.path.split("/").slice(0, -1).join(" / "),
            })),
        () => [],
      );
    const people = org
      ? core.members(org.id).then(
          (all) =>
            (all ?? []).map((one) => ({
              id: one.id,
              name: one.name || one.id,
            })),
          () => [],
        )
      : Promise.resolve([]);
    void Promise.all([pages, people]).then(
      ([pages, people]) => current && setFound({ pages, people }),
    );
    return () => {
      current = false;
    };
  }, [commandsOpen, core, space, org]);
  const commands: Command[] = [
    ...found.pages.map((page): Command => ({
      key: `page:${page.id}`,
      label: page.name,
      group: "pages",
      icon: <FileTextIcon />,
      // In Cowork a page is told apart by the one above it.
      where: shownTab?.menu === "cowork" ? page.above : t("menu.cowork"),
      run: () => {
        enter({ space, menu: "cowork" }, { drill: true });
        setOpening({ id: page.id });
      },
    })),
    ...(state.read?.bots ?? []).map((bot): Command => ({
      key: `bot:${bot.name}`,
      label: bot.name,
      group: "bots",
      icon: <HubAvatar id={bot.name} size={18} />,
      where: t("menu.bots"),
      run: () => {
        enter({ space: YOU, menu: "bots" });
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
        enter({ space, menu: "people" });
        setMember({ id: one.id });
      },
    })),
    ...(Object.keys(SETTINGS_WORDS) as (keyof typeof SETTINGS_WORDS)[]).map(
      (to): Command => ({
        key: `settings:${to}`,
        label: t(SETTINGS_WORDS[to]),
        group: "settings",
        icon: <SettingsIcon />,
        where: t("shell.settings"),
        run: () =>
          enter({ space, menu: "settings" }, { drill: true, section: to }),
      }),
    ),
    ...(admin ? ADMIN_SECTIONS : []).map((to): Command => ({
      key: `admin:${to}`,
      label: t(ADMIN_WORDS[to]),
      group: "settings",
      icon: <SettingsIcon />,
      where: t("menu.admin"),
      run: () => {
        enter({ space, menu: "admin" });
        setAdminSection(to);
      },
    })),
    ...menus.map((menu): Command => {
      const Icon = MENU_ICONS[menu];
      return {
        key: `go:${menu}`,
        label: wordOf(menu),
        group: "go",
        icon: <Icon />,
        run: () => enter({ space, menu }),
      };
    }),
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
      where: t("menu.cowork"),
      run: () => askCowork(ask),
    })),
    {
      key: "new",
      label: t("shell.newTab"),
      group: "commands",
      icon: <CommandIcon />,
      keys: NEW_TAB,
      run: newTab,
    },
    {
      key: "close",
      label: t("commands.closeTab"),
      group: "commands",
      icon: <CommandIcon />,
      keys: CLOSE_TAB,
      run: closeShown,
    },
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
      setUndoFailure(t("shell.undoFailed", { reason: message(error, t) }));
    });
  };

  return (
    <StarsContext.Provider value={stars}>
      <LooksContext.Provider value={looks}>
        <PlaceStateContext.Provider
          value={
            state.blocked?.state ??
            (state.read ? ListingState.ListingRead : undefined)
          }
        >
          <UpdatesProvider core={core}>
            <Shell
              bleed={
                ((shown === "chat" ||
                  shown === "settings" ||
                  shown === "people" ||
                  shown === "admin" ||
                  shown === "inbox" ||
                  shown === "cowork") &&
                  !signingIn) ||
                // Bots fills the room once it has a bot to show.
                (shown === "bots" &&
                  !signingIn &&
                  (!!org || (!state.blocked && !!state.read?.bots.length)))
              }
              wide={
                (shown === "home" || shown === "store" || shown === "chat") &&
                !signingIn
              }
              nests={!!active && NESTS.has(active as MenuKey)}
              column={
                <SpaceMenu
                  spaces={[
                    { id: YOU, name: t("shell.you"), initial: youInitial },
                    ...orgs.map((one) => ({ id: one.id, name: one.name })),
                  ]}
                  space={space}
                  choose={(id) =>
                    enter(
                      { space: id, menu: id === YOU ? "chat" : "home" },
                      { drill: true },
                    )
                  }
                  join={() =>
                    enter(
                      { space, menu: "settings" },
                      { drill: true, section: "join" },
                    )
                  }
                  home={org ? () => enter({ space, menu: "home" }) : undefined}
                  homeCurrent={active === "home"}
                  items={menus}
                  current={
                    active === "settings" ||
                    active === "store" ||
                    active === "home"
                      ? undefined
                      : active
                  }
                  open={!folded}
                  fold={(out) => setFolded(!out)}
                  pick={(menu) => enter({ space, menu })}
                  waiting={space === YOU ? 0 : waiting}
                  yours={yours + held}
                  search={() => setCommandsOpen(true)}
                  store={
                    signedIn ? () => enter({ space, menu: "store" }) : undefined
                  }
                  storeCurrent={active === "store"}
                  settings={() => enter({ space, menu: "settings" })}
                  settingsCurrent={active === "settings"}
                  account={
                    <>
                      {keyringLocked && (
                        <KeyringNotice
                          core={core}
                          done={() => setUnlockTried((n) => n + 1)}
                        />
                      )}
                      {signedIn !== undefined && (signedIn || !signingIn) && (
                        <AccountMenu
                          signedIn={signedIn}
                          person={person}
                          signIn={() => setSigningIn(true)}
                          signOut={signOut}
                        />
                      )}
                    </>
                  }
                  action={
                    active === "chat" ? (
                      <Button
                        variant="ghost"
                        size="icon-xs"
                        aria-label={t("chat.new")}
                        title={t("chat.new")}
                        aria-expanded={finding}
                        onClick={() => {
                          setFolded(false);
                          setFinding(!finding);
                        }}
                      >
                        <PlusIcon aria-hidden />
                      </Button>
                    ) : active === "cowork" ? (
                      <>
                        <Button
                          variant="ghost"
                          size="icon-xs"
                          aria-label={t("cowork.ui.newPage")}
                          title={t("cowork.ui.newPage")}
                          onClick={() => askCowork("top")}
                        >
                          <PlusIcon aria-hidden />
                        </Button>
                        <DropdownMenu>
                          <DropdownMenuTrigger asChild>
                            <Button
                              variant="ghost"
                              size="icon-xs"
                              aria-label={t("cowork.ui.more")}
                              title={t("cowork.ui.more")}
                            >
                              <MoreHorizontalIcon aria-hidden />
                            </Button>
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align="start" className="w-auto">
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
                    ) : active === "inbox" ? (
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
                    ) : (
                      active === "bots" && (
                        <Button
                          variant="ghost"
                          size="icon-xs"
                          aria-label={t(org ? "orgBots.offer" : "chat.newBot")}
                          title={t(org ? "orgBots.offer" : "chat.newBot")}
                          onClick={org ? () => setOffering(true) : newBot}
                        >
                          <PlusIcon aria-hidden />
                        </Button>
                      )
                    )
                  }
                />
              }
              banner={<ScreenIndicator core={core} />}
              tabs={
                <TabBar
                  tabs={openTabs.map((tab): Tab => ({
                    key: tabKey(tab),
                    label:
                      tab.menu === "home"
                        ? spaceName(tab.space)
                        : tab.menu === "settings" ||
                            tab.menu === "store" ||
                            tab.space === YOU
                          ? wordOf(tab.menu)
                          : `${spaceName(tab.space)} · ${wordOf(tab.menu)}`,
                    store: tab.menu === "store",
                    initial:
                      tab.menu === "store"
                        ? ""
                        : tab.space === YOU
                          ? youInitial
                          : ([...spaceName(tab.space)][0] ?? ""),
                    current:
                      shownTab !== undefined &&
                      tabKey(tab) === tabKey(shownTab),
                    closable: openTabs.length > 1,
                  }))}
                  select={(key) => {
                    const tab = openTabs.find((one) => tabKey(one) === key);
                    if (tab) enter(tab);
                  }}
                  close={closeTab}
                  more={more.map((menu) => ({
                    key: menu,
                    label: wordOf(menu),
                  }))}
                  open={(key) => {
                    const menu = menus.find((one) => one === key);
                    if (menu)
                      enter({ space, menu }, { drill: true, newTab: true });
                  }}
                  newOpen={newOpen}
                  setNewOpen={setNewOpen}
                />
              }
            >
              <UpdateNotice core={core} />
              {accountFailure && (
                <p role="alert" className="text-xs text-danger">
                  {accountFailure}
                </p>
              )}
              {personFailure && (
                <p role="alert" className="text-xs text-danger">
                  {personFailure}
                </p>
              )}
              {undoFailure && (
                <p role="alert" className="text-xs text-danger">
                  {undoFailure}
                </p>
              )}
              {accessed && (
                <p role="status" className="text-xs text-muted-foreground">
                  {t("shell.accessNotice", { organization: accessed })}{" "}
                  <button
                    type="button"
                    className="underline-offset-4 hover:underline"
                    onClick={() => setAccessed(undefined)}
                  >
                    {t("shell.accessNoticeDismiss")}
                  </button>
                </p>
              )}
              {troubles.map((trouble) => (
                <p
                  key={`${trouble.organization}/${trouble.name}`}
                  role="alert"
                  className="text-xs text-danger"
                >
                  {t(
                    trouble.failures > 0
                      ? "shell.accessTrouble"
                      : "shell.accessTroubleFull",
                    {
                      organization: trouble.organization,
                      name: trouble.name,
                      failures: trouble.failures,
                      error: trouble.error || "—",
                    },
                  )}
                </p>
              ))}
              {registrationEnded && (
                <p role="status" className="text-xs text-muted-foreground">
                  {t("shell.registrationEnded", registrationEnded)}{" "}
                  <button
                    type="button"
                    className="underline-offset-4 hover:underline"
                    onClick={() => setRegistrationEnded(undefined)}
                  >
                    {t("shell.accessNoticeDismiss")}
                  </button>
                </p>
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
                  cancel={() => go("bots")}
                />
              ) : shown === "chat" ? (
                <Chat
                  core={core}
                  finding={finding}
                  setFinding={setFinding}
                  opened={openedChat}
                  newBot={newBot}
                  signInToClaude={() =>
                    enter(
                      { space, menu: "settings" },
                      { drill: true, section: "ai" },
                    )
                  }
                  scope={orgChat}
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
                        bot={state.read?.bots.find((bot) => bot.name === id)}
                        now={Date.now()}
                        changed={retry}
                        paused={paused}
                        close={close}
                        quote={quote}
                      />
                    )
                  }
                />
              ) : shown === "inbox" ? (
                <Inbox
                  core={core}
                  // Signed out, there is no organization mail to read.
                  orgMail={signedIn ? orgMailCore.list : undefined}
                  olderOrgMail={signedIn ? orgMailCore.older : undefined}
                  organizations={orgNames}
                  registrations={core.registrations}
                  cowork={core}
                  account={person?.id}
                  openLink={core.openLink}
                  openCowork={openCowork}
                  composing={composing}
                  setComposing={setComposing}
                  openChat={(participant, message) => {
                    go("chat");
                    setOpenedChat({ participant, message });
                  }}
                />
              ) : shown === "cowork" ? (
                <Cowork
                  key={space}
                  core={core}
                  space={space}
                  title={spaceName(space)}
                  canvasImages={
                    space === YOU ? (id) => canvasImagesOf(core, id) : undefined
                  }
                  opening={opening}
                  openLink={core.openLink}
                  account={person?.id}
                  accountFailure={personFailure}
                  readAccount={() => setPersonAsked((n) => n + 1)}
                />
              ) : shown === "home" && org && joined ? (
                <OrgHome
                  core={core}
                  org={joined}
                  admin={!!admin}
                  review={() => {
                    setAdminSection("requests");
                    enter({ space, menu: "admin" });
                  }}
                  openNode={(id) => {
                    enter({ space, menu: "cowork" }, { drill: true });
                    setOpening({ id });
                  }}
                  // With nothing for today the organization opens
                  // on its chats (ADR-0364, S3·1), unless the
                  // person has left the home by the time that is
                  // read.
                  nothing={() => {
                    if (askedView.current === "home")
                      enter({ space, menu: "chat" });
                  }}
                />
              ) : shown === "bots" && org ? (
                <OrgBots
                  core={core}
                  org={org}
                  offering={offering}
                  setOffering={setOffering}
                  bots={state.read?.bots}
                  botsChanged={retry}
                  paused={paused}
                  chat={chatWith}
                />
              ) : shown === "people" && org && joined ? (
                <OrgPeople
                  core={core}
                  org={joined}
                  role={role?.org === org.id ? role.role : ""}
                  admin={!!admin}
                  manage={() => {
                    setAdminSection("members");
                    go("admin");
                  }}
                  changed={readOrganizations}
                  opened={member}
                  chat={chatWith}
                />
              ) : shown === "admin" && org && joined ? (
                <OrgAdmin
                  core={core}
                  org={joined}
                  role={role?.org === org.id ? role.role : ""}
                  section={adminSection}
                  show={setAdminSection}
                  changed={readOrganizations}
                />
              ) : shown === "store" && inStore ? (
                <Store core={core} />
              ) : shown === "store" && org ? (
                <OProducts core={core} org={org.id} />
              ) : shown === "settings" ? (
                <Settings
                  core={core}
                  section={section}
                  show={showSection}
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
                />
              )}
              <Commands
                commands={commands}
                open={commandsOpen}
                setOpen={setCommandsOpen}
                cowork={shownTab?.menu === "cowork"}
              />
              {undo && <Toast done={undo} undo={takeBack} dismiss={dismiss} />}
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
        </PlaceStateContext.Provider>
      </LooksContext.Provider>
    </StarsContext.Provider>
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
}: {
  state: State;
  retry: () => void;
  core: Core;
  open?: string;
  setOpen: (name?: string) => void;
  paused: (done: Undoable) => void;
  admitAsked: { current: boolean };
  newBot: () => void;
  chat: (bot: string) => void;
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
      <div className="px-6 empty:hidden">
        <ClaudeLogin core={core} waiting={read.bots.some(waitsForModel)} />
      </div>
      <BotList
        core={core}
        bots={read.bots}
        selected={open}
        open={setOpen}
        newBot={newBot}
        changed={retry}
        paused={paused}
        chat={chat}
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
