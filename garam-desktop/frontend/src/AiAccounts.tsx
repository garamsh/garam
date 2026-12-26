import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { dayClock } from "./dayClock";
import { Badge } from "@garam/design/ui/badge";
import { SettingsSwitch } from "@garam/design/settings/frame";
import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { EllipsisIcon, GripVerticalIcon, PlusIcon } from "lucide-react";
import { useCallback, useContext, useEffect, useState } from "react";

import { ClaudeInstall } from "./ClaudeInstall";
import { ClaudeLogin } from "./ClaudeLogin";
import { EngineLogo } from "./EngineLogo";
import { useFormat, useT } from "./i18n";
import { codeOf, message } from "./message";
import type { Word } from "./messages.en";
import type { CloudAccount, Core } from "./place";
import { PlaceStateContext } from "./PlaceState";
import {
  ADDS,
  ACCOUNTS_EVERY,
  CONSOLE,
  ENGINES,
  needsSignIn,
  NEW_ACCOUNT,
  type ShownAccount,
  SIGNS_IN,
  accountName,
  shownAccount,
  type UsageLimit,
  useAccounts,
} from "./accounts";
import { SIGN_IN, SignInButton, SignInStep } from "./SignIns";

// The codes of a daemon this account cannot use at all.
const PLACE_REFUSED = ["place.unreachable", "place.not_admitted"];

const WINDOWS: Record<UsageLimit["window"], Word> = {
  fiveHour: "aiAccounts.fiveHour",
  week: "aiAccounts.week",
};

interface LoginRead {
  forbidden: boolean;
  notInstalled: boolean;
}

// The AI accounts of Settings: a card for each engine this PC keeps
// accounts of, and a row for each account. No account carries a
// credential, so the page holds none.
export function AiAccounts({ core }: { core: Core }) {
  const t = useT();
  const place = useContext(PlaceStateContext);
  const { engines, refresh } = useAccounts();
  const [login, setLogin] = useState<LoginRead>();
  // Read once, so the switch and every card's order say the same.
  const { auto, setAuto, failed: autoFailed } = useAuto(core);
  const [commands, setCommands] = useState<Record<string, string>>({});

  const readLogin = useCallback(() => {
    return core.login().then(
      (answer) =>
        setLogin({
          forbidden: answer.state === "forbidden",
          notInstalled: answer.login?.state === "notInstalled",
        }),
      (error: unknown) => console.error(error),
    );
  }, [core]);
  useEffect(() => {
    void readLogin();
    refresh();
  }, [readLogin, refresh, place]);
  useEffect(() => {
    void core
      .engines()
      .then(
        (all) =>
          setCommands(
            Object.fromEntries(all.map((e) => [e.id, e.signIn.command])),
          ),
        console.error,
      );
  }, [core]);

  if (login?.forbidden) {
    return <p className="text-sm">{t("aiAccounts.forbidden")}</p>;
  }
  const read = ENGINES.flatMap((engine) => {
    const answer = engines[engine.harness]?.answer;
    return answer?.state === "read"
      ? [
          {
            ...engine,
            accounts: (answer.accounts ?? []).map((account) =>
              shownAccount({ ...account, label: accountName(account, t) }),
            ),
          },
        ]
      : [];
  });
  const state = (harness: string) => engines[harness]?.answer?.state;
  // An engine whose first read failed keeps its card.
  const unread = ENGINES.filter(
    ({ harness }) =>
      !engines[harness]?.answer && engines[harness]?.failure !== undefined,
  );
  // Where the daemon keeps no Claude accounts, the PC's one Claude
  // login is signed in as before.
  const alone = state(ADDS) === "daemonOlder" || state(ADDS) === "none";
  // Where no engine was read at all, one line says it for all of them.
  const failure = ENGINES.map((e) => engines[e.harness]?.failure).find(Boolean);
  if (read.length === 0 && failure) {
    return (
      <div role="alert" className="flex items-center gap-3">
        <p className="text-sm">
          {PLACE_REFUSED.includes(codeOf(failure)?.code ?? "")
            ? message(failure, t)
            : t("aiAccounts.loadFailed")}
        </p>
        <Button variant="outline" size="sm" onClick={refresh}>
          {t("aiAccounts.retry")}
        </Button>
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-4">
      {core.accountSwitching &&
        read.some((engine) => engine.accounts.length > 1) && (
          <AutoSwitch
            auto={auto}
            setAuto={setAuto}
            failed={autoFailed}
            codexSeveral={read.some(
              (e) => e.harness === "codex" && e.accounts.length > 1,
            )}
          />
        )}
      {alone && <ClaudeLogin core={core} always checked={readLogin} />}
      {ENGINES.map((engine) => {
        const shown = read.find((one) => one.harness === engine.harness);
        if (shown) {
          return (
            <Engine
              key={engine.harness}
              core={core}
              auto={auto}
              {...shown}
              command={commands[engine.harness] ?? ""}
              notInstalled={engine.harness === ADDS && !!login?.notInstalled}
              onCheck={readLogin}
            />
          );
        }
        return unread.includes(engine) ? (
          <Unread key={engine.harness} {...engine} retry={refresh} />
        ) : null;
      })}
      <Records core={core} />
    </div>
  );
}

// The card of an engine whose accounts could not be read.
function Unread({
  harness,
  name,
  retry,
}: {
  harness: string;
  name: string;
  retry: () => void;
}) {
  const t = useT();
  return (
    <section
      aria-label={name}
      className="flex flex-col rounded-2xl border bg-card"
    >
      <div className="flex min-h-15 items-center gap-3 px-5">
        <EngineLogo harness={harness} />
        <h2 className="flex-1 text-base font-title">{name}</h2>
      </div>
      <div role="alert" className="flex items-center gap-3 px-5 pb-4">
        <p className="text-sm text-destructive">{t("aiAccounts.loadFailed")}</p>
        <Button variant="outline" size="sm" onClick={retry}>
          {t("aiAccounts.retry")}
        </Button>
      </div>
    </section>
  );
}

// Whether the person has been asked about moving on by itself, which is
// asked once on this PC.
const ASKED = "garam-desktop:account-auto-switch-asked";

function asked() {
  try {
    return localStorage.getItem(ASKED) === "1";
  } catch {
    return false;
  }
}

function AutoSwitch({
  auto,
  setAuto,
  failed,
  codexSeveral,
}: {
  // Absent until the place has answered, or where it has no switch.
  auto?: boolean;
  setAuto: (on: boolean) => void;
  // The place did not take the last change, so the switch stands as it was.
  failed: boolean;
  codexSeveral: boolean;
}) {
  const t = useT();
  const [asking, setAsking] = useState(false);
  if (auto === undefined) return null;
  const turnOn = () => {
    try {
      localStorage.setItem(ASKED, "1");
    } catch {
      // Without storage the person is asked again.
    }
    setAsking(false);
    setAuto(true);
  };
  return (
    <div className="flex min-h-15 items-center justify-between gap-3 rounded-2xl border bg-card px-5 py-2">
      <div className="flex min-w-0 flex-col">
        <span className="text-name font-semibold">{t("aiAccounts.auto")}</span>
        {failed && (
          <p role="alert" className="text-sm text-destructive">
            {t("aiAccounts.changeFailed")}
          </p>
        )}
      </div>
      <SettingsSwitch
        label={t("aiAccounts.auto")}
        checked={auto}
        onChange={(on) => {
          if (!on) setAuto(false);
          else if (asked()) setAuto(true);
          else setAsking(true);
        }}
      />
      <AlertDialog open={asking} onOpenChange={setAsking}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("aiAccounts.auto")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("aiAccounts.autoAsk")}
              {codexSeveral && ` ${t("aiAccounts.openaiTerms")}`}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("aiAccounts.cancel")}</AlertDialogCancel>
            <AlertDialogAction onClick={turnOn}>
              {t("aiAccounts.turnOn")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}

// The place's own setting of moving on by itself, where it has one.
function useAuto(core: Core) {
  const [auto, set] = useState<boolean>();
  const switching = core.accountSwitching;
  useEffect(() => {
    void switching?.auto().then(set, console.error);
  }, [switching]);
  const [failed, setFailed] = useState(false);
  const setAuto = (on: boolean) => {
    setFailed(false);
    void switching?.setAuto(on).then(
      () => set(on),
      (error: unknown) => {
        console.error(error);
        setFailed(true);
      },
    );
  };
  return { auto, setAuto, failed };
}

function Engine({
  core,
  auto,
  harness,
  name,
  accounts,
  command,
  notInstalled,
  onCheck,
}: {
  core: Core;
  auto?: boolean;
  harness: string;
  name: string;
  accounts: ShownAccount[];
  // What the owner runs to sign the engine in, where the app does not.
  command: string;
  notInstalled: boolean;
  onCheck: () => unknown;
}) {
  const t = useT();
  const { engines, signing, signIn, change } = useAccounts();
  const clouds = useClouds(harness === ADDS ? core : undefined);
  const onCloud = clouds.all.some((cloud) => cloud.inUse);
  const [dragged, setDragged] = useState<number>();
  const [removing, setRemoving] = useState<ShownAccount>();
  const changeFailed = engines[harness]?.changeFailed;
  // An order on its way to the daemon, which the next one waits for.
  const [moving, setMoving] = useState(false);
  const signsIn = SIGNS_IN.includes(harness);
  const adds = harness === ADDS;
  // An engine with no login at all shows the button that makes one.
  const none = accounts.every((account) => account.state === "missing");

  const move = (from: number, to: number) => {
    if (to < 0 || to >= accounts.length || from === to) return;
    const ids = accounts.map((a) => a.id);
    ids.splice(to, 0, ...ids.splice(from, 1));
    setMoving(true);
    void change(harness, () => core.orderAccounts(harness, ids)).finally(() =>
      setMoving(false),
    );
  };
  // An older place has no account in use, and follows the order. One that
  // knows Console accounts has none where the person is yet to choose one.
  const inUse = accounts.some((account) => account.inUse);
  const switching =
    inUse || accounts.some((account) => account.method)
      ? core.accountSwitching
      : undefined;
  return (
    <section
      aria-label={name}
      className="flex flex-col rounded-2xl border bg-card"
    >
      <div className="flex min-h-15 items-center gap-3 px-5">
        <EngineLogo harness={harness} />
        <h2 className="flex-1 text-base font-title">{name}</h2>
        {notInstalled ? null : none ? (
          signsIn && (
            <SignInButton
              harness={harness}
              account={accounts[0]?.id ?? NEW_ACCOUNT}
              className={SIGN_IN}
            />
          )
        ) : adds ? (
          <Button
            variant="ghost"
            size="icon"
            className="-mr-1 text-muted-foreground"
            aria-label={t("aiAccounts.add")}
            title={t("aiAccounts.add")}
            onClick={() => signIn(harness, NEW_ACCOUNT)}
          >
            <PlusIcon className="size-4.75" />
          </Button>
        ) : null}
      </div>
      {notInstalled ? (
        <div className="px-5 pb-4">
          <ClaudeInstall
            openLink={core.openLink}
            about={t("claude.notInstalled")}
            onCheck={onCheck}
          />
        </div>
      ) : none ? (
        signsIn ? (
          <SignInStep
            harness={harness}
            account={accounts[0]?.id ?? ""}
            className="px-5 pb-4"
          />
        ) : (
          <p className="px-5 pb-4 text-sm text-muted-foreground">
            {t("aiAccounts.command", { command })}
          </p>
        )
      ) : (
        <ul className="flex flex-col">
          {accounts.map((account, i) => (
            <Row
              key={account.id}
              harness={harness}
              // The bots run on the cloud, whatever the place has in use.
              account={onCloud ? { ...account, inUse: undefined } : account}
              signsIn={signsIn}
              command={command}
              // Order matters only where the accounts follow one
              // another, which they do by themselves where the place
              // has no switch for it. The handle is the switch's.
              order={
                (!switching || auto) && accounts.length > 1
                  ? {
                      busy: moving,
                      up: i > 0 ? () => move(i, i - 1) : undefined,
                      down:
                        i < accounts.length - 1
                          ? () => move(i, i + 1)
                          : undefined,
                      handle: auto
                        ? {
                            drag: () => setDragged(i),
                            drop: () => {
                              if (dragged !== undefined) move(dragged, i);
                              setDragged(undefined);
                            },
                            // A drag given up lands nowhere.
                            end: () => setDragged(undefined),
                          }
                        : undefined,
                    }
                  : undefined
              }
              use={
                onCloud
                  ? () =>
                      void change(harness, async () => {
                        const answer =
                          account.inUse || !switching?.use
                            ? await core.listAccounts(harness)
                            : await switching.use(harness, account.id);
                        await clouds.leave();
                        return answer;
                      })
                  : switching?.use &&
                      (accounts.length > 1 || !inUse) &&
                      !account.inUse
                    ? () =>
                        void change(harness, () =>
                          switching.use!(harness, account.id),
                        )
                    : undefined
              }
              // The daemon removes every account but the engine's own.
              remove={
                account.id === "default"
                  ? undefined
                  : () => setRemoving(account)
              }
            />
          ))}
        </ul>
      )}
      {clouds.all.map((cloud) => (
        <CloudRow
          key={cloud.id}
          cloud={cloud}
          busy={clouds.busy}
          signedOut={cloud.signIn || clouds.signedOut}
          use={clouds.use}
          leave={clouds.leave}
          signIn={clouds.signIn}
        />
      ))}
      {clouds.failed && (
        <p role="alert" className="px-5 pb-4 text-sm text-destructive">
          {t("aiAccounts.changeFailed")}
        </p>
      )}
      {signing[harness]?.account === NEW_ACCOUNT && (
        <div className="mx-5 flex flex-col gap-1 border-t py-3">
          <p className="text-xs text-muted-foreground">
            {t("aiAccounts.risk")}
          </p>
          <SignInStep harness={harness} account={NEW_ACCOUNT} />
        </div>
      )}
      {changeFailed && (
        <p role="alert" className="px-5 pb-4 text-sm text-destructive">
          {t("aiAccounts.changeFailed")}
        </p>
      )}
      <AlertDialog
        open={!!removing}
        onOpenChange={(open) => !open && setRemoving(undefined)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t("aiAccounts.removeTitle", { account: removing?.label ?? "" })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("aiAccounts.removeWarning")}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("aiAccounts.cancel")}</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={() => {
                const id = removing!.id;
                setRemoving(undefined);
                void change(harness, () => core.removeAccount(harness, id));
              }}
            >
              {t("aiAccounts.remove")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </section>
  );
}

// The names the clouds' makers give them, by CloudAccount.id.
const CLOUDS: Record<string, string> = {
  foundry: "Microsoft Foundry",
  bedrock: "Amazon Bedrock",
  vertex: "Google Vertex AI",
};

// The refusals of a cloud the person is signed out of.
const SIGNED_OUT = ["cloud.sign_in", "secret.no_cloud_key"];

// The clouds of core, read again as the accounts are. One that cannot be
// read is not shown.
function useClouds(core: Core | undefined) {
  const clouds = core?.clouds;
  const [all, setAll] = useState<CloudAccount[]>([]);
  const [failed, setFailed] = useState(false);
  const [signedOut, setSignedOut] = useState(false);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!clouds) return;
    const read = () => void clouds.list().then(setAll, console.error);
    read();
    const every = setInterval(read, ACCOUNTS_EVERY);
    return () => clearInterval(every);
  }, [clouds]);
  const run = async (call: () => Promise<CloudAccount[]>) => {
    setFailed(false);
    setBusy(true);
    try {
      setAll(await call());
      setSignedOut(false);
    } catch (error) {
      console.error(error);
      if (SIGNED_OUT.includes(codeOf(error)?.code ?? "")) setSignedOut(true);
      else setFailed(true);
    } finally {
      setBusy(false);
    }
  };
  return {
    all,
    failed,
    signedOut,
    busy,
    use: () => run(() => clouds!.use()),
    leave: () => run(() => clouds!.leave()),
    signIn: () => run(() => clouds!.signIn()),
  };
}

// A cloud Claude Code's settings name, treated as an API key is.
function CloudRow({
  cloud,
  busy,
  signedOut,
  use,
  leave,
  signIn,
}: {
  cloud: CloudAccount;
  busy: boolean;
  signedOut: boolean;
  use: () => unknown;
  leave: () => unknown;
  signIn: () => unknown;
}) {
  const t = useT();
  const label = `${CLOUDS[cloud.id] ?? cloud.id} · ${cloud.where}`;
  return (
    <div
      role="group"
      aria-label={label}
      className="mr-5 ml-3.5 flex min-h-19 flex-wrap items-center gap-x-3.5 gap-y-2 border-t py-2"
    >
      <div className="flex min-w-40 flex-1 flex-wrap items-center gap-2.5">
        <span className="flex min-w-0 flex-col">
          <span className="truncate text-sm font-choice">{label}</span>
          {cloud.gone && (
            <span className="text-xs text-destructive">
              {t("aiAccounts.cloudGone")}
            </span>
          )}
          {!cloud.gone && signedOut && (
            <span className="text-xs text-destructive">
              {t(
                cloud.refresh
                  ? "aiAccounts.cloudSignIn"
                  : "aiAccounts.cloudSignInSelf",
              )}
            </span>
          )}
        </span>
        {cloud.id === "foundry" && (
          <span className="text-xs text-muted-foreground">
            {t("aiAccounts.apiKey")}
          </span>
        )}
        {cloud.inUse && (
          <Badge className="h-5.5 rounded-lg bg-foreground text-caption font-semibold text-background">
            {t("aiAccounts.inUse")}
          </Badge>
        )}
      </div>
      {!cloud.gone && signedOut && cloud.refresh && (
        <Button
          variant="outline"
          disabled={busy}
          className="h-8.5 min-w-18 rounded-row border-edge text-table font-semibold dark:border-edge dark:bg-transparent"
          onClick={signIn}
        >
          {t("aiAccounts.signInAgain")}
        </Button>
      )}
      {(cloud.inUse || cloud.canUse) && (
        <Button
          variant="outline"
          disabled={busy}
          className="mr-9.5 h-8.5 min-w-18 rounded-row border-edge text-table font-semibold dark:border-edge dark:bg-transparent"
          onClick={cloud.inUse ? leave : use}
        >
          {t(cloud.inUse ? "aiAccounts.cloudLeave" : "aiAccounts.use")}
        </Button>
      )}
    </div>
  );
}

interface Order {
  busy: boolean;
  up?: () => void;
  down?: () => void;
  handle?: { drag: () => void; drop: () => void; end: () => void };
}

function Row({
  harness,
  account,
  signsIn,
  command,
  order,
  use,
  remove,
}: {
  harness: string;
  account: ShownAccount;
  signsIn: boolean;
  command: string;
  order?: Order;
  use?: () => void;
  remove?: () => void;
}) {
  const t = useT();
  const format = useFormat();
  const { signIn } = useAccounts();
  const [menu, setMenu] = useState(false);
  const needed = needsSignIn(account);
  const clock = (at: string) => dayClock(at, format);
  const again = signsIn ? () => signIn(harness, account.id) : undefined;
  const hasMenu = !!(again || remove || order);
  return (
    <li
      className="mr-5 ml-3.5 flex min-h-19 flex-col justify-center border-t"
      onDragOver={order?.handle && ((event) => event.preventDefault())}
      onDrop={order?.handle?.drop}
      onContextMenu={(event) => {
        // A field keeps its own menu, which pastes.
        const field = (event.target as Element).closest("input, textarea");
        if (!hasMenu || field) return;
        event.preventDefault();
        setMenu(true);
      }}
    >
      <div className="flex flex-wrap items-center gap-x-3.5 gap-y-2 py-2">
        {order?.handle && (
          <button
            type="button"
            draggable
            onDragStart={order.handle.drag}
            onDragEnd={order.handle.end}
            aria-label={t("aiAccounts.move", { account: account.label })}
            className="cursor-grab rounded-sm text-muted-foreground opacity-55 outline-none focus-visible:opacity-100 focus-visible:ring-3 focus-visible:ring-ring/50"
            onKeyDown={(event) => {
              const step =
                event.key === "ArrowUp"
                  ? order.up
                  : event.key === "ArrowDown"
                    ? order.down
                    : undefined;
              if (!step) return;
              event.preventDefault();
              step();
            }}
          >
            <GripVerticalIcon className="size-4" />
          </button>
        )}
        <div className="flex min-w-40 flex-1 flex-wrap items-center gap-2.5">
          <span className="flex min-w-0 flex-col">
            <span className="truncate text-sm font-choice">
              {account.label}
            </span>
            {account.method === CONSOLE && (
              <span className="text-xs text-muted-foreground">
                {t("aiAccounts.consoleName")}
              </span>
            )}
          </span>
          {account.kind === "apiKey" && (
            <span className="text-xs text-muted-foreground">
              {t("aiAccounts.apiKey")}
            </span>
          )}
          {account.inUse && (
            <Badge className="h-5.5 rounded-lg bg-foreground text-caption font-semibold text-background">
              {t("aiAccounts.inUse")}
            </Badge>
          )}
          {/* A reached limit's own line says when the account is back. */}
          {!account.usage?.some(
            (limit) => limit.limited && (limit.resetsAt || account.restGuessed),
          ) &&
            account.state === "resting" &&
            account.restUntil && (
              <span className="text-xs text-destructive">
                {account.restGuessed
                  ? t("aiAccounts.limited")
                  : t("aiAccounts.resets", { time: clock(account.restUntil) })}
              </span>
            )}
        </div>
        {account.usage && (
          <div className="grid w-59 grid-cols-[auto_1fr_auto] gap-x-3 gap-y-1.75">
            {account.usage.map((limit) => (
              <Usage
                key={limit.window}
                account={account.label}
                limit={limit}
                clock={clock}
              />
            ))}
          </div>
        )}
        {/* Together, so a narrow window keeps them at the row's end. */}
        <div className="ml-auto flex items-center gap-3.5">
          <span className="flex min-w-18 justify-end">
            {needed && signsIn && (
              <SignInButton
                harness={harness}
                account={account.id}
                className={SIGN_IN}
              />
            )}
            {use && !needed && (
              <Button
                variant="outline"
                className="h-8.5 w-18 rounded-row border-edge text-table font-semibold dark:border-edge dark:bg-transparent"
                onClick={use}
              >
                {t("aiAccounts.use")}
              </Button>
            )}
          </span>
          <span className="flex w-6 justify-end">
            {hasMenu && (
              <DropdownMenu open={menu} onOpenChange={setMenu}>
                <DropdownMenuTrigger asChild>
                  <Button
                    variant="ghost"
                    size="icon-xs"
                    className="text-muted-foreground"
                    aria-label={t("aiAccounts.more", {
                      account: account.label,
                    })}
                  >
                    <EllipsisIcon className="size-4.5" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="w-auto">
                  {again && (
                    <DropdownMenuItem onSelect={again}>
                      {t("aiAccounts.signInAgain")}
                    </DropdownMenuItem>
                  )}
                  {order?.up && (
                    <DropdownMenuItem disabled={order.busy} onSelect={order.up}>
                      {t("aiAccounts.up")}
                    </DropdownMenuItem>
                  )}
                  {order?.down && (
                    <DropdownMenuItem
                      disabled={order.busy}
                      onSelect={order.down}
                    >
                      {t("aiAccounts.down")}
                    </DropdownMenuItem>
                  )}
                  {remove && (
                    <DropdownMenuItem variant="destructive" onSelect={remove}>
                      {t("aiAccounts.remove")}
                    </DropdownMenuItem>
                  )}
                </DropdownMenuContent>
              </DropdownMenu>
            )}
          </span>
        </div>
      </div>
      {needed && !signsIn && (
        <p className="pb-3 text-sm text-muted-foreground">
          {t("aiAccounts.command", { command })}
        </p>
      )}
      <SignInStep harness={harness} account={account.id} className="pb-3" />
    </li>
  );
}

// One limit's bar. A share the engine did not say has none.
function Usage({
  account,
  limit,
  clock,
}: {
  account: string;
  limit: UsageLimit;
  clock: (at: string) => string;
}) {
  const t = useT();
  // Read from state, as a render must not read the clock itself.
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const every = setInterval(() => setNow(Date.now()), ACCOUNTS_EVERY);
    return () => clearInterval(every);
  }, []);
  // A limit past its reset says nothing of now.
  if (limit.resetsAt && Date.parse(limit.resetsAt) <= now) return null;
  const percent = limit.limited ? 100 : limit.percent;
  if (percent === undefined) return null;
  const name = t(WINDOWS[limit.window]);
  return (
    <div
      className="col-span-3 grid grid-cols-subgrid items-center text-xs leading-normal text-muted-foreground"
      title={t("aiAccounts.asOf", { time: clock(limit.asOf) })}
    >
      <span className="min-w-10.5 whitespace-nowrap">{name}</span>
      <div
        role="meter"
        aria-label={`${account} ${name}`}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={percent}
        className="h-1.25 overflow-hidden rounded-full bg-muted"
      >
        <div
          className={limit.limited ? "h-full bg-destructive" : "h-full bg-ok"}
          style={{ width: `${percent}%` }}
        />
      </div>
      <span
        className={`min-w-18.5 text-right whitespace-nowrap tabular-nums ${limit.limited ? "text-destructive" : "text-foreground"}`}
      >
        {limit.limited
          ? limit.resetsAt
            ? t("aiAccounts.resets", { time: clock(limit.resetsAt) })
            : t("aiAccounts.limited")
          : `${Math.round(percent)}%`}
      </span>
    </div>
  );
}

// The records of earlier runs the daemon could not move (ACCT-8): a
// button that opens their folders, shown only where there are some.
function Records({ core }: { core: Core }) {
  const t = useT();
  const [left, setLeft] = useState<string[]>([]);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    void Promise.all(
      ENGINES.map(async ({ harness }) =>
        (await core.leftRecords(harness))?.length ? [harness] : [],
      ),
    ).then((all) => setLeft(all.flat()), console.error);
  }, [core]);
  if (left.length === 0) return null;
  const open = () => {
    setFailed(false);
    for (const harness of left) {
      void core.openLeftRecords(harness).catch((error: unknown) => {
        console.error(error);
        setFailed(true);
      });
    }
  };
  return (
    <div className="flex flex-wrap items-center gap-x-3">
      <Button
        variant="link"
        size="sm"
        className="px-0 text-muted-foreground"
        onClick={open}
      >
        {t("aiAccounts.openRecords")}
      </Button>
      {failed && (
        <p role="alert" className="text-sm text-destructive">
          {t("aiAccounts.openRecordsFailed")}
        </p>
      )}
    </div>
  );
}
