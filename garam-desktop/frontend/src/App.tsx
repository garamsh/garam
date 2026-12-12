import { Button } from "@garam/design/ui/button";
import { Skeleton } from "@garam/design/ui/skeleton";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import type { Person } from "./account";
import { AccountMenu } from "./AccountMenu";
import { BotScreen } from "./BotScreen";
import { Chat } from "./Chat";
import { ConnectDialog } from "./ConnectDialog";
import { ClaudeLogin } from "./ClaudeLogin";
import { ClusterLeftBehind } from "./ClusterLeftBehind";
import { BotList } from "./BotList";
import { Documents } from "./Documents";
import { Inbox } from "./Inbox";
import { message } from "./message";
import { type Participant, Kind } from "./hub";
import { LooksContext } from "./HubAvatar";
import type { Overview } from "./organization";
import { NewBotCard } from "./NewBotCard";
import type { AccessTrouble, Bot, Core, Listing, OpenedChat } from "./place";
import { NotAdmitted, ServiceDown, Unsupported } from "./PlaceState";
import { Products, useWaitingCount } from "./Products";
import { Settings, type SettingsSection } from "./Settings";
import { Shell } from "./Shell";
import { Sidebar } from "./Sidebar";
import { type MenuId, parsePrefs, type SidebarPrefs } from "./sidebarPrefs";
import { SignIn } from "./SignIn";
import { type Star, StarsContext, useStoredStars } from "./stars";

import { useLanguage, useT } from "./i18n";
import { moveStored, useStored } from "./stored";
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

// A screen of the window: one the sidebar names, or the card a bot is
// made with, "first" where it is the PC's first.
type View = MenuId | "settings" | "new" | "first";

// The window: the shell holding the sidebar and the screen it names,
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
  const [section, setSection] = useState<SettingsSection>("here");
  const [open, setOpen] = useState<string>();
  // The item a clicked notification opened, a new object each click.
  const [openedItem, setOpenedItem] = useState<{ item: string }>();
  // The chat a clicked notification opened, a new object each click.
  const [openedChat, setOpenedChat] = useState<OpenedChat>();
  // The document a star opened, a new object each click.
  const [openedDocument, setOpenedDocument] = useState<{ id: string }>();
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
  // The sidebar and the stars are kept for each user apart, so nothing
  // is read or kept until it is known whose they are.
  const user =
    signedIn === false
      ? "local"
      : signedIn && person
        ? `user:${person.name}`
        : undefined;
  const [prefs, setPrefs] = useStored(user && `${user}:sidebar`, parsePrefs);
  const changePrefs = useCallback(
    (to: Partial<SidebarPrefs>) => setPrefs((old) => ({ ...old, ...to })),
    [setPrefs],
  );
  const setClosed = useCallback(
    (closed: boolean) => changePrefs({ closed }),
    [changePrefs],
  );
  const stars = useStoredStars(user && `${user}:stars`);
  const waiting = useWaitingCount(core);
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
  const orgs = overview?.joined ?? [];
  const org = orgs.find((one) => one.id === overview?.current);
  const chooseOrg = (id: string) => {
    if (id === "" && view === "store") go("bots");
    core.chooseOrganization(id).then(readOrganizations, readOrganizations);
  };
  // With no organization there is no Store to be on.
  const shown = view === "store" && !org ? "bots" : view;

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
  // The app opens on the chats where there is a bot, and on making the
  // first one where there is none. Until the daemon answers, its own
  // screen says why.
  useEffect(() => {
    if (view !== undefined || !state.read || hub === undefined) return;
    if (state.read.bots.length || looks.size) setView("chat");
    // Unread participants leave no telling that there is no bot.
    else setView(hub ? "first" : "bots");
  }, [view, state.read, hub, looks]);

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
      onOpenItem((item) => {
        setSigningIn(false);
        setView("store");
        setOpenedItem({ item });
      }),
    [onOpenItem],
  );
  // This PC only has no Store, so an opened item goes to the first
  // organization joined.
  useEffect(() => {
    if (openedItem && overview && !overview.current && overview.joined?.[0])
      void core
        .chooseOrganization(overview.joined[0].id)
        .then(readOrganizations, readOrganizations);
  }, [openedItem, overview, core, readOrganizations]);

  // Leaving for another screen forgets what a click had opened.
  const go = (to: View) => {
    setSigningIn(false);
    setOpenedItem(undefined);
    setOpenedChat(undefined);
    setOpenedDocument(undefined);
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
  const openStar = ({ kind, id }: Star) => {
    if (kind === "chat") {
      go("chat");
      setOpenedChat({ participant: id, message: "" });
    } else if (kind === "document") {
      go("documents");
      setOpenedDocument({ id });
    } else {
      go("bots");
      setOpen(id);
    }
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
            closed={prefs.closed}
            setClosed={setClosed}
            wide={
              (shown === "settings" ||
                shown === "store" ||
                shown === "bots" ||
                shown === "chat") &&
              !signingIn
            }
            sidebar={
              <Sidebar
                prefs={prefs}
                change={changePrefs}
                orgs={orgs}
                org={org}
                current={
                  shown === undefined || shown === "new" || shown === "first"
                    ? "bots"
                    : shown
                }
                go={go}
                openStar={openStar}
                chooseOrg={chooseOrg}
                orgSettings={() => showSection("here")}
                joinOrg={() => showSection("join")}
                settings={() => go("settings")}
                waiting={waiting}
                account={
                  signedIn !== undefined &&
                  (signedIn || !signingIn) && (
                    <AccountMenu
                      signedIn={signedIn}
                      person={person}
                      compact={prefs.collapsed}
                      signIn={() => setSigningIn(true)}
                      signOut={signOut}
                    />
                  )
                }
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
                opened={openedChat}
                newBot={newBot}
                botSettings={(bot) => {
                  go("bots");
                  setOpen(bot);
                }}
              />
            ) : shown === "inbox" ? (
              <Inbox core={core} />
            ) : shown === "documents" ? (
              <Documents core={core} opened={openedDocument} />
            ) : shown === "store" && org ? (
              <Products core={core} org={org.id} opened={openedItem} />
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
        <p role="alert" className="text-xs text-danger">
          {t("shell.checkFailedNow", { reason: failure })}
        </p>
      )}
      <ClaudeLogin core={core} waiting={read.bots.some(waitsForModel)} />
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
      <ClusterLeftBehind core={core} bots={read.bots.map((bot) => bot.name)} />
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
