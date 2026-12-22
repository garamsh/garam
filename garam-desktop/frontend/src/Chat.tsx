import { Button } from "@garam/design/ui/button";
import { BotMessageSquareIcon } from "lucide-react";
import {
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import { ClaudeInstall } from "./ClaudeInstall";
import type { CoworkCore } from "./cowork";
import { useT } from "./i18n";
import { ChatList } from "./ChatList";
import { declaredAI, useAIWords } from "./botAI";
import { Conversation } from "./Conversation";
import { EmptyPane } from "./EmptyPane";
import {
  type ChatBot,
  type HubCore,
  Kind,
  OWNER,
  type Participant,
  type Sent,
} from "./hub";
import { MessagesLoading } from "./Loading";
import { message } from "./message";
import { NewChat } from "./NewChat";
import { PlacedStatus } from "./PlacedStatus";
import {
  type Core,
  ListingState,
  LoginState,
  type OpenedChat,
  SignInKind,
} from "./place";
import { PlaceStateContext } from "./PlaceState";
import { atWork } from "./state";
import { usePolled } from "./usePolled";

// What the chat screen asks of the core besides the hub: which bots
// work, where each runs and on which engine, and whether this PC's
// bots are signed in to Claude.
export type ChatCore = HubCore &
  Pick<Core, "listBots" | "readBot" | "engines" | "login" | "daemonStatus">;

// The chats of the owner, one with each bot it runs, and the one
// opened: a person, or a bot another runs, gets a message in the
// Inbox. opened is a chat to open at its message, as a clicked
// notification asks, a new object each click. profile draws the
// profile of the bot a chat is with beside it (ADR-0365): this PC's by
// its name, a cluster's by itself. finding shows the dialog a chat is
// started from.
// scope narrows the chats to an organization's bots, one chat with each
// (ADR-0270), and adds the bots it placed on its clusters that the
// person may chat with (ADR-0303), each named by the place it runs on
// as the console names it.
export function Chat({
  core,
  opened,
  profile,
  newBot,
  signInToClaude,
  finding,
  setFinding,
  scope,
  cowork,
  account,
  openCowork,
  openLink,
}: {
  core: ChatCore;
  // The Cowork a task made from a message goes to; without tasks in it,
  // none is made.
  cowork?: CoworkCore;
  // Who is signed in.
  account?: string;
  openCowork?: (space: string, page: string, comment?: string) => void;
  openLink?: (url: string) => void;
  // The organization whose chat this is: its id, its name and the bots
  // of this PC it chats with, by id.
  scope?: { id: string; name: string; bots: ReadonlySet<string> };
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
  const [open, setOpen] = useState<Participant>();
  // The message of the open chat a click asked to show.
  const [shown, setShown] = useState<OpenedChat>();
  // The participant a click named whom the hub does not hold.
  const [missing, setMissing] = useState<string>();
  // The open chat's bot has its profile beside the chat.
  const [profiled, setProfiled] = useState(false);
  // What was typed in each chat and not sent, by id.
  const [drafts, setDrafts] = useState<Readonly<Record<string, string>>>({});
  // The opened last acted on, so a later read of the participants
  // does not open it again.
  const acted = useRef<OpenedChat>(undefined);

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
  // The bots the organization placed on its clusters, undefined until
  // the platform says; none outside an organization.
  const org = scope?.id;
  const [cluster, setCluster] = useState<readonly ChatBot[]>();
  const [clusterFailure, setClusterFailure] = useState<string>();
  useEffect(() => {
    setCluster(org ? undefined : []);
    setClusterFailure(undefined);
    if (!org) return;
    let current = true;
    core.chatBots(org).then(
      (list) => current && setCluster(list),
      (error) => {
        if (!current) return;
        setCluster([]);
        setClusterFailure(message(error));
      },
    );
    return () => {
      current = false;
    };
  }, [core, org]);
  // A cluster's bot by its grn, which is the id it is chatted with by.
  const onCluster = useMemo(
    () => new Map((cluster ?? []).map((one) => [one.grn, one] as const)),
    [cluster],
  );
  // Everyone the owner can chat with: the bots it runs, on this PC or
  // a cluster.
  const bots = useMemo(
    () =>
      all &&
      cluster && [
        ...all.filter(
          (one) => one.kind === "bot" && (!scope || scope.bots.has(one.id)),
        ),
        ...cluster.map((one): Participant => ({
          id: one.grn,
          kind: Kind.KindBot,
          name: one.name,
          role: "",
          look: "",
        })),
      ],
    [all, scope, cluster],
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
                t("place.named", {
                  place: t("place.cluster"),
                  name: one.instanceName,
                }),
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
  // Whether this PC holds no Claude login its bots can answer with,
  // read again as a chat opens and as the service comes and goes.
  const place = useContext(PlaceStateContext);
  const [noClaude, setNoClaude] = useState<"login" | "install">();
  const readClaude = useCallback(() => {
    core.login().then(
      (answer) => {
        const state =
          answer.state === LoginState.LoginRead ? answer.login?.state : "";
        setNoClaude(
          state === "notInstalled"
            ? "install"
            : state === "missing" ||
                state === "expired" ||
                answer.state === LoginState.LoginNone
              ? "login"
              : undefined,
        );
      },
      () => setNoClaude(undefined),
    );
  }, [core]);
  useEffect(() => readClaude(), [readClaude, place, open?.id]);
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
  const chats = useMemo(() => {
    const had = [...last.keys()]
      .map((id) => bots?.find((one) => one.id === id))
      .filter((one) => one !== undefined);
    return open && !had.some((one) => one.id === open.id)
      ? [open, ...had]
      : had;
  }, [last, bots, open]);
  const working = useMemo(
    () => new Set(listing.data?.bots?.filter(atWork).map((bot) => bot.name)),
    [listing.data],
  );
  // Whether the last read of the place says which bots work.
  const placeRead =
    !listing.failure && listing.data?.state === ListingState.ListingRead;
  // With nothing named, the latest chat shows, or the first bot where
  // there is none yet.
  useEffect(() => {
    if (open || opened || !bots || !chatsRead.data) return;
    const first = chats[0] ?? bots[0];
    if (first) setOpen(first);
  }, [open, opened, bots, chatsRead.data, chats]);
  useEffect(() => {
    if (!opened || !bots || acted.current === opened) return;
    acted.current = opened;
    const other = bots.find((one) => one.id === opened.participant);
    setOpen(other);
    setShown(other && opened);
    setMissing(other ? undefined : opened.participant);
  }, [opened, bots]);
  // Opens one as the owner chooses, with no message a click named.
  const choose = (one: Participant) => {
    setShown(undefined);
    setMissing(undefined);
    setOpen(one);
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
    return words(bot && declaredAI(bot));
  };

  const pane = () => {
    if (open) {
      // A bot on a cluster: this PC neither runs it nor knows its task,
      // its settings, and its chat carries no files.
      const placed = onCluster.has(open.id);
      return (
        <Conversation
          key={open.id}
          core={core}
          other={open}
          shown={shown}
          // Unknown where the place did not answer.
          working={
            open.kind !== "bot" || !placeRead || placed
              ? undefined
              : working.has(open.id)
          }
          files={!placed}
          cluster={placed}
          draft={drafts[open.id] ?? ""}
          setDraft={(next) =>
            setDrafts((now) => ({
              ...now,
              [open.id]:
                typeof next === "function" ? next(now[open.id] ?? "") : next,
            }))
          }
          where={where.get(open.id)}
          ai={aiOf(open)}
          status={
            placed && <PlacedStatus core={core} bot={onCluster.get(open.id)!} />
          }
          profile={
            open.kind === "bot" ? () => setProfiled(!profiled) : undefined
          }
          profiled={profiled}
          sent={chatsRead.refresh}
          tasks={
            cowork?.tasks &&
            openLink && {
              cowork,
              calls: cowork.tasks,
              space: scope?.id ?? "",
              account,
              openCowork,
              openLink,
            }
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
              open.kind === "bot" &&
              noClaude &&
              signsHere.has(open.harness || "claude-code") &&
              (noClaude === "install" ? (
                <div className="rounded-lg border bg-muted/50 py-2 pr-2 pl-3">
                  <ClaudeInstall
                    openLink={openLink}
                    about={t("chat.noClaudeCode", { name: open.name })}
                    onCheck={readClaude}
                  />
                </div>
              ) : (
                <p
                  role="status"
                  className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2 rounded-lg border bg-muted/50 py-2 pr-2 pl-3 text-sm"
                >
                  <span>{t("chat.noClaude", { name: open.name })}</span>
                  <Button size="sm" onClick={signInToClaude}>
                    {t("claude.signIn")}
                  </Button>
                </p>
              ))
            )
          }
        />
      );
    }
    if (!bots && !failure) {
      return (
        <div className="mx-auto w-full max-w-3xl px-7 py-7">
          <MessagesLoading />
        </div>
      );
    }
    if (bots?.length === 0 && scope) {
      return (
        <EmptyPane
          icon={BotMessageSquareIcon}
          line={t("chat.orgNone", { organization: scope.name })}
        />
      );
    }
    if (bots?.length === 0) {
      return (
        <EmptyPane
          icon={BotMessageSquareIcon}
          heading
          line={t("chat.noneTitle")}
          action={<Button onClick={newBot}>{t("chat.newBot")}</Button>}
        />
      );
    }
    return null;
  };
  return (
    <>
      <ChatList
        chats={chats}
        everyone={bots ?? []}
        unread={unread}
        open={open?.id}
        choose={choose}
        reading={!failure && (!bots || !chatsRead.data)}
      />
      {finding && (
        <NewChat
          everyone={bots ?? []}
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
          {[
            whereFailure && t("chat.whereFailed", { reason: whereFailure }),
            enginesFailure &&
              t("chat.enginesFailed", { reason: enginesFailure }),
            clusterFailure &&
              t("chat.clusterFailed", { reason: clusterFailure }),
            listing.failure &&
              t("chat.workingFailed", { reason: listing.failure }),
            chatsRead.failure &&
              t("chat.chatsFailed", { reason: chatsRead.failure }),
          ]
            .filter((line) => line)
            .map((line) => (
              <p
                key={line}
                role="alert"
                className="px-7 pt-3 text-xs text-danger"
              >
                {line}
              </p>
            ))}
          {failure && (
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
        {open?.kind === "bot" &&
          profiled &&
          profile(
            { id: open.id, cluster: onCluster.get(open.id) },
            () => setProfiled(false),
            (words) =>
              setDrafts((now) => ({
                ...now,
                [open.id]: `${now[open.id] ? `${now[open.id]}\n` : ""}> ${words}\n\n`,
              })),
          )}
      </div>
    </>
  );
}
