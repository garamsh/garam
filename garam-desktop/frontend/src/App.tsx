import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { PencilIcon, PlusIcon } from "lucide-react";
import { Skeleton } from "@garam/design/ui/skeleton";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import type { Person } from "./account";
import { AccountMenu } from "./AccountMenu";
import { BotScreen } from "./BotScreen";
import { Cowork } from "./Cowork";
import { Chat } from "./Chat";
import { ConnectDialog } from "./ConnectDialog";
import { ClaudeLogin } from "./ClaudeLogin";
import { ClusterLeftBehind } from "./ClusterLeftBehind";
import { BotList } from "./BotList";
import { OrgDocuments } from "./OrgDocuments";
import { Documents, type DocumentsAsk } from "./Documents";
import { Inbox } from "./Inbox";
import { OrgAdmin, type AdminSection } from "./OrgAdmin";
import { OrgBots } from "./OrgBots";
import { OrgPeople } from "./OrgPeople";
import { message } from "./message";
import { type Participant, Kind } from "./hub";
import { LooksContext } from "./HubAvatar";
import { administers, type Overview } from "./organization";
import { NewBotCard } from "./NewBotCard";
import type { AccessTrouble, Bot, Core, Listing, OpenedChat } from "./place";
import { NotAdmitted, ServiceDown, Unsupported } from "./PlaceState";
import { OProducts } from "./OProducts";
import { useWaitingCount } from "./waiting";
import { Settings, type SettingsSection } from "./Settings";
import { Shell } from "./Shell";
import { ChatDock } from "./ChatDock";
import { ColumnHeader } from "./ListColumn";
import { Rail } from "./Rail";
import { MENU_WORDS, type MenuKey, menuOf, YOU } from "./shellMenu";
import { SpaceMenu } from "./SpaceMenu";
import { type Command, Commands } from "./Commands";
import { useShortcuts } from "./shortcuts";
import { CLOSE_TAB, COMMANDS, NEW_TAB, type Tab, TabBar } from "./TabBar";
import { SignIn } from "./SignIn";
import { Store } from "./Store";
import { StarsContext, useStoredStars } from "./stars";

import { useLanguage, useT } from "./i18n";
import { moveStored } from "./stored";
import { Toast, type Undoable } from "./Toast";
import { UpdateNotice } from "./UpdateNotice";
import { UpdatesProvider } from "./updates";
import { waitsForModel } from "./state";
import { type PcConnection, useConnection } from "./useConnection";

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

// A screen of the window: one a menu names, Settings, or the card a
// bot is made with, "first" where it is the PC's first.
type Screen =
  | "chat"
  | "cowork"
  | "documents"
  | "bots"
  | "inbox"
  | "store"
  | "people"
  | "admin";
type View = Screen | "settings" | "new" | "first";

// A screen kept open in the tab bar: a menu of a space, or Settings.
interface OpenTab {
  space: string;
  menu: MenuKey | "settings" | "store";
}
// The Store is no organization's: one tab whatever space is shown.
const tabKey = ({ space, menu }: OpenTab) =>
  menu === "store" ? menu : `${space}|${menu}`;

// The window: the shell holding the rail, the column and the screen it names,
// or the sign-in.
export function App({ core }: { core: Core }) {
  const { refresh: refreshLanguage, forget: forgetLanguage } = useLanguage();
  const t = useT();
  const { listBots, participants } = core;
  // Absent until the first reads say which screen to open on.
  const [view, setView] = useState<View>();
  // The hub's participants as last read: null where they could not be,
  // absent until the core answers.
  const [hub, setHub] = useState<Participant[] | null>();
  const [section, setSection] = useState<SettingsSection>("profile");
  const [open, setOpen] = useState<string>();
  // The offer form of the organization's Bots is shown.
  const [offering, setOffering] = useState(false);
  const [adminSection, setAdminSection] = useState<AdminSection>("overview");
  // The item a clicked notification opened, a new object each click.
  const [wantsProducts, setWantsProducts] = useState(false);
  // The chat a clicked notification opened, a new object each click.
  const [openedChat, setOpenedChat] = useState<OpenedChat>();
  // The document a star opened, a new object each click.
  const [openedDocument, setOpenedDocument] = useState<{ id: string }>();
  // Whether the column beside the rail shows a menu's list, and not the
  // space's menu.
  // The Store, as the rail opens it, is the screen of the products.
  const [inStore, setInStore] = useState(false);
  // Whether the Chat list is finding someone to start a chat with.
  const [finding, setFinding] = useState(false);
  // Whether the Inbox shows a new message being written.
  const [composing, setComposing] = useState(false);
  // What the + of Documents asked for, a new object each click.
  const [documentsAsk, setDocumentsAsk] = useState<DocumentsAsk>();
  const [column, setColumn] = useState<"menu" | "list">("list");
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
  const [connecting, setConnecting] = useState(false);
  const [accountFailure, setAccountFailure] = useState<string>();
  const connection = useConnection(core);
  // Who is signed in, absent until the core could read it.
  const [person, setPerson] = useState<Person>();
  const [personFailure, setPersonFailure] = useState<string>();
  // Whether the daemon holds this PC's finished registration, absent
  // until the core answers.
  const [connected, setConnected] = useState<boolean>();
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
  }, [readOrganizations, signedIn]);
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
      : (view === "people" || view === "admin") && !org
        ? "bots"
        : view === "admin" && !admin
          ? "people"
          : view;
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
  // organization's Cowork, the first of its menu, and on making the
  // first bot where there is none. Until the daemon answers, its own
  // screen says why.
  useEffect(() => {
    if (view !== undefined || !state.read || hub === undefined) return;
    if (state.read.bots.length || looks.size) setView(org ? "cowork" : "chat");
    // Unread participants leave no telling that there is no bot.
    else setView(hub ? "first" : "bots");
  }, [view, state.read, hub, looks, org]);

  useEffect(() => {
    core.signedIn().then(setSignedIn, (error: unknown) => {
      setAccountFailure(
        t("shell.readSignInFailed", { reason: message(error, t) }),
      );
    });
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
  }, [core, signedIn]);

  // Asked with each read that finds no bot, where the button would be.
  const emptyAt =
    state.read && !state.read.bots.length ? state.read.at : undefined;
  useEffect(() => {
    if (emptyAt === undefined) return;
    let current = true;
    core.connected().then(
      (answer) => current && setConnected(answer),
      // Unanswered, the button stays, with its warning.
      () => current && setConnected(false),
    );
    return () => {
      current = false;
    };
  }, [core, emptyAt]);
  // No account is signed in, so none's language is this PC's.
  useEffect(() => {
    if (signedIn === false) forgetLanguage();
  }, [signedIn, forgetLanguage]);
  const signedInNow = () => {
    setSigningIn(false);
    setSignedIn(true);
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
  const signOut = () => {
    setAccountFailure(undefined);
    core.signOut().then(
      () => {
        setSignedIn(false);
        setConnecting(false);
        connection.reset();
      },
      (error: unknown) => {
        setAccountFailure(
          t("shell.signOutFailed", { reason: message(error, t) }),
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
  const { onOpenItem } = core;
  useEffect(
    () =>
      onOpenItem(() => {
        setSigningIn(false);
        setView("store");
        setWantsProducts(true);
      }),
    [onOpenItem],
  );
  // A notified item opens the organization's Products, where its work
  // board and received orders are (ADR-0275). This PC only has none, so
  // it goes to the first organization joined.
  useEffect(() => {
    if (wantsProducts && overview && !overview.current && overview.joined?.[0])
      void core
        .chooseOrganization(overview.joined[0].id)
        .then(readOrganizations, readOrganizations);
  }, [wantsProducts, overview, core, readOrganizations]);

  // Leaving for another screen forgets what a click had opened.
  const go = (to: View) => {
    setSigningIn(false);
    setWantsProducts(false);
    setOpenedChat(undefined);
    setOpenedDocument(undefined);
    setInStore(false);
    setView(to);
  };
  const newBot = () => go("new");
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
          : MENU_WORDS[menu],
    );

  // Opens a screen in the space it is of, switching to the space first,
  // and keeps it in the tab bar. The column then shows its list, or the
  // space's menu where it is not to drill down.
  const enter = (
    to: OpenTab,
    how: { drill: boolean; section?: SettingsSection } = { drill: true },
    kept = openTabs,
  ) => {
    setTabs(
      kept.some((tab) => tabKey(tab) === tabKey(to)) ? kept : [...kept, to],
    );
    const open = () => {
      setColumn(how.drill ? "list" : "menu");
      if (to.menu === "settings") showSection(how.section ?? "profile");
      else if (to.menu === "store") {
        go("store");
        setInStore(true);
      } else go(to.menu === "products" ? "store" : to.menu);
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
  const commands: Command[] = [
    { key: "new", label: t("shell.newTab"), keys: NEW_TAB, run: newTab },
    {
      key: "close",
      label: t("commands.closeTab"),
      keys: CLOSE_TAB,
      run: closeShown,
    },
    {
      key: "commands",
      label: t("commands.list"),
      keys: COMMANDS,
      run: () => setCommandsOpen(true),
    },
    ...menus.map((menu) => ({
      key: menu,
      label: t("commands.open", { name: wordOf(menu) }),
      run: () => enter({ space, menu }),
    })),
  ];
  // A chat of the dock opened on the Chat screen.
  const openChat = (bot: Participant) => {
    enter({ space, menu: "chat" });
    setOpenedChat({ participant: bot.id, message: "" });
  };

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
        <UpdatesProvider core={core}>
          <Shell
            bleed={
              ((shown === "chat" ||
                shown === "people" ||
                shown === "admin" ||
                shown === "inbox" ||
                shown === "cowork" ||
                shown === "documents") &&
                !signingIn) ||
              // Bots fills the room once it has a bot to show.
              (shown === "bots" &&
                !signingIn &&
                (!!org || (!state.blocked && !!state.read?.bots.length)))
            }
            wide={
              (shown === "settings" || shown === "store" || shown === "chat") &&
              !signingIn
            }
            rail={
              <Rail
                youInitial={youInitial}
                orgs={orgs}
                space={space}
                choose={(id) =>
                  enter(
                    { space: id, menu: id === YOU ? "chat" : "cowork" },
                    { drill: false },
                  )
                }
                join={() =>
                  enter(
                    { space, menu: "settings" },
                    { drill: true, section: "join" },
                  )
                }
                openStore={
                  signedIn ? () => enter({ space, menu: "store" }) : undefined
                }
                storeCurrent={active === "store"}
                settings={() => enter({ space, menu: "settings" })}
                settingsCurrent={active === "settings"}
                account={
                  signedIn !== undefined &&
                  (signedIn || !signingIn) && (
                    <AccountMenu
                      signedIn={signedIn}
                      person={person}
                      signIn={() => setSigningIn(true)}
                      signOut={signOut}
                    />
                  )
                }
              />
            }
            menu={
              column === "menu" || !active ? (
                <SpaceMenu
                  title={spaceName(space)}
                  items={menuOf(space, admin)}
                  current={
                    active === "settings" || active === "store"
                      ? undefined
                      : active
                  }
                  waiting={space === YOU ? 0 : waiting}
                  pick={(menu) => enter({ space, menu })}
                />
              ) : undefined
            }
            header={
              active && (
                <ColumnHeader
                  title={wordOf(active)}
                  back={() => setColumn("menu")}
                  backLabel={t("shell.backToMenu", {
                    name: spaceName(space),
                  })}
                  action={
                    active === "chat" ? (
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t("chat.new")}
                        title={t("chat.new")}
                        aria-expanded={finding}
                        onClick={() => setFinding(!finding)}
                      >
                        <PlusIcon aria-hidden />
                      </Button>
                    ) : active === "inbox" ? (
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t("inbox.newMessage")}
                        title={t("inbox.newMessage")}
                        aria-pressed={composing}
                        onClick={() => setComposing(!composing)}
                      >
                        <PencilIcon aria-hidden />
                      </Button>
                    ) : active === "documents" && !org ? (
                      <DropdownMenu>
                        <DropdownMenuTrigger
                          aria-label={t("docs.new")}
                          title={t("docs.new")}
                          className="flex size-8 items-center justify-center rounded-md text-muted-foreground hover:bg-sidebar-accent"
                        >
                          <PlusIcon aria-hidden className="size-4" />
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end">
                          <DropdownMenuItem
                            onSelect={() =>
                              setDocumentsAsk({ what: "document" })
                            }
                          >
                            {t("docs.newDocument")}
                          </DropdownMenuItem>
                          <DropdownMenuItem
                            onSelect={() => setDocumentsAsk({ what: "folder" })}
                          >
                            {t("docs.newFolder")}
                          </DropdownMenuItem>
                        </DropdownMenuContent>
                      </DropdownMenu>
                    ) : (
                      active === "bots" && (
                        <Button
                          variant="ghost"
                          size="icon-sm"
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
              )
            }
            tabs={
              <TabBar
                tabs={openTabs.map((tab): Tab => ({
                  key: tabKey(tab),
                  label:
                    tab.menu === "settings" ||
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
                    shownTab !== undefined && tabKey(tab) === tabKey(shownTab),
                  closable: openTabs.length > 1,
                }))}
                select={(key) => {
                  const tab = openTabs.find((one) => tabKey(one) === key);
                  if (tab) enter(tab);
                }}
                close={closeTab}
                more={more.map((menu) => ({ key: menu, label: wordOf(menu) }))}
                open={(key) => {
                  const menu = menus.find((one) => one === key);
                  if (menu) enter({ space, menu });
                }}
                newOpen={newOpen}
                setNewOpen={setNewOpen}
              />
            }
            dock={
              <ChatDock
                core={core}
                openFull={openChat}
                shown={!(space !== YOU && shown === "chat")}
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
              <NewBotCard core={core} first created={created} />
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
                scope={orgChat}
                botSettings={(bot) => {
                  go("bots");
                  setOpen(bot);
                }}
              />
            ) : shown === "inbox" ? (
              <Inbox
                core={core}
                organizations={orgNames}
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
                subtitle={
                  space === YOU
                    ? t("cowork.youSubtitle", {
                        name: person?.name ?? t("shell.you"),
                      })
                    : undefined
                }
                documents={() => enter({ space, menu: "documents" })}
              />
            ) : shown === "documents" && org ? (
              <OrgDocuments
                core={core}
                organization={org.id}
                name={org.name}
                opened={openedDocument}
              />
            ) : shown === "documents" ? (
              <Documents
                core={core}
                opened={openedDocument}
                ask={documentsAsk}
                organizations={orgNames}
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
              />
            ) : shown === "admin" && org && joined ? (
              <OrgAdmin
                core={core}
                org={joined}
                role={role?.org === org.id ? role.role : ""}
                section={adminSection}
                show={setAdminSection}
                products={() => go("store")}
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
                org={org}
                overview={overview}
                changed={readOrganizations}
                account={{
                  signedIn,
                  person,
                  signIn: () => setSigningIn(true),
                  signOut,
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
                signedIn={signedIn}
                connection={connection}
                connected={connected}
                connect={() => setConnecting(true)}
                admitAsked={admitAsked}
              />
            )}
            {connecting && (
              <ConnectDialog
                core={core}
                connection={connection}
                close={() => setConnecting(false)}
              />
            )}
            <Commands
              commands={commands}
              open={commandsOpen}
              setOpen={setCommandsOpen}
            />
            {undo && <Toast done={undo} undo={takeBack} dismiss={dismiss} />}
          </Shell>
        </UpdatesProvider>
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
  signedIn,
  connection: { at },
  connected,
  connect,
  admitAsked,
  newBot,
}: {
  state: State;
  retry: () => void;
  core: Core;
  open?: string;
  setOpen: (name?: string) => void;
  paused: (done: Undoable) => void;
  signedIn?: boolean;
  connection: PcConnection;
  connected?: boolean;
  connect: () => void;
  admitAsked: { current: boolean };
  newBot: () => void;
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
        <h1 className="text-2xl font-bold tracking-tight">
          {t("shell.checkFailedTitle")}
        </h1>
        <p role="alert" className="text-sm text-muted-foreground">
          {failure}
        </p>
        <Button onClick={retry} disabled={busy}>
          {busy ? t("shell.checking") : t("shell.tryAgain")}
        </Button>
      </div>
    );
  }
  const selected = open ?? read.bots[0]?.name;
  const registered =
    connected || (at.step === "held" && at.registration.state === "Registered");
  const empty = registered
    ? { detail: t("shell.emptyConnected") }
    : {
        detail: t("shell.emptyNotConnected"),
        action: signedIn && connected === false && (
          <div className="flex flex-col items-start gap-2">
            <Button onClick={connect}>{t("shell.connectPc")}</Button>
            <p className="text-xs text-muted-foreground">
              {t("shell.alreadyConnected")}
            </p>
          </div>
        ),
      };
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
        bots={read.bots}
        selected={selected}
        open={setOpen}
        newBot={newBot}
        empty={empty}
      >
        {selected !== undefined && (
          <BotScreen
            key={selected}
            name={selected}
            bot={read.bots.find((bot) => bot.name === selected)}
            now={Date.now()}
            core={core}
            changed={retry}
            paused={paused}
          />
        )}
      </BotList>
      <div className="px-6 empty:hidden">
        <ClusterLeftBehind
          core={core}
          bots={read.bots.map((bot) => bot.name)}
        />
      </div>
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
