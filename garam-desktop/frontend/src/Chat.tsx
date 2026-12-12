import { Button } from "@garam/design/ui/button";
import {
  type SetStateAction,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import { BotConversations } from "./BotConversations";
import { useFormat, useT } from "./i18n";
import { BotInbox } from "./BotInbox";
import { ChatList } from "./ChatList";
import { Conversation } from "./Conversation";
import {
  DEFAULT_THREAD,
  type HubCore,
  type Participant,
  type Thread,
} from "./hub";
import { message } from "./message";
import { nameOf } from "./names";
import type { Core, OpenedChat } from "./place";
import { clock, stateOf } from "./state";
import { usePolled } from "./usePolled";

// What the chat screen asks of the core besides the hub: which bots
// work, where each runs and on which engine.
export type ChatCore = HubCore & Pick<Core, "listBots" | "readBot" | "engines">;

// The list of the bots' conversations and the one opened. opened is a
// chat to open at its message, as a clicked notification asks, a new
// object each click. botSettings opens a bot's settings.
export function Chat({
  core,
  opened,
  botSettings,
  newBot,
}: {
  core: ChatCore;
  opened?: OpenedChat;
  botSettings: (bot: string) => void;
  // Asks for the card a bot is made with.
  newBot: () => void;
}) {
  const t = useT();
  const format = useFormat();
  // Absent until the core answers.
  const [all, setAll] = useState<Participant[]>();
  const [failure, setFailure] = useState<string>();
  const [open, setOpen] = useState<Participant>();
  // The open conversation of that bot: DEFAULT_THREAD or a topic's id.
  const [threadId, setThreadId] = useState(DEFAULT_THREAD);
  // Each bot's open conversations, by bot id.
  const [threads, setThreads] = useState<ReadonlyMap<string, Thread[]>>(
    new Map(),
  );
  const [threadFailure, setThreadFailure] = useState<string>();
  // The bots whose thread list could not be read, with why.
  const [unread, setUnread] = useState<ReadonlyMap<string, string>>(new Map());
  const [createFailure, setCreateFailure] = useState<string>();
  // The message of the open chat a click asked to show.
  const [shown, setShown] = useState<OpenedChat>();
  // The participant a click named whom the hub does not hold.
  const [missing, setMissing] = useState<string>();
  // What was typed in each conversation and not sent, by bot id and
  // conversation.
  const [drafts, setDrafts] = useState<Readonly<Record<string, string>>>({});
  const [mailing, setMailing] = useState(false);
  const [reading, setReading] = useState(false);
  // The opened last acted on, so a later read of the participants
  // does not open it again.
  const acted = useRef<OpenedChat>(undefined);

  // Where each bot runs and the engines' names, once the core says.
  const [where, setWhere] = useState<ReadonlyMap<string, string>>(new Map());
  const [engines, setEngines] = useState<ReadonlyMap<string, string>>(
    new Map(),
  );
  const listing = usePolled(core.listBots);

  const read = useCallback(() => {
    setFailure(undefined);
    core.participants().then(setAll, (error) => setFailure(message(error)));
  }, [core]);
  useEffect(read, [read]);
  const bots = useMemo(() => all?.filter((one) => one.kind === "bot"), [all]);
  // What the core could not say about where the bots run or which
  // engines there are.
  const [whereFailure, setWhereFailure] = useState<string>();
  const [enginesFailure, setEnginesFailure] = useState<string>();
  useEffect(() => {
    if (!bots) return;
    let current = true;
    void Promise.allSettled(
      bots.map(async (bot) => {
        const read = await core.readBot(bot.id);
        return [
          bot.id,
          read.settings.environment.runtime || t("settings.thisPc"),
        ] as const;
      }),
    ).then((results) => {
      if (!current) return;
      setWhere(
        new Map(
          results.flatMap((one) =>
            one.status === "fulfilled" ? [one.value] : [],
          ),
        ),
      );
      const failed = results.find((one) => one.status === "rejected");
      setWhereFailure(failed && message(failed.reason));
    });
    return () => {
      current = false;
    };
  }, [core, bots, t]);
  useEffect(() => {
    core.engines().then(
      (list) => {
        setEngines(new Map(list.map((one) => [one.id, one.name])));
        setEnginesFailure(undefined);
      },
      (error) => setEnginesFailure(message(error)),
    );
  }, [core]);
  const readThreads = useCallback(async () => {
    if (!bots) return;
    const results = await Promise.allSettled(
      bots.map(async (bot) => [bot.id, await core.threads(bot.id)] as const),
    );
    setThreads(
      new Map(
        results.flatMap((one) =>
          one.status === "fulfilled" ? [one.value] : [],
        ),
      ),
    );
    const failed = results.find((one) => one.status === "rejected");
    setThreadFailure(failed && message(failed.reason));
    setUnread(
      new Map(
        results.flatMap((one, index) =>
          one.status === "rejected"
            ? [[bots[index].id, message(one.reason)] as const]
            : [],
        ),
      ),
    );
  }, [core, bots]);
  useEffect(() => {
    void readThreads();
  }, [readThreads]);
  const topics = useMemo(
    () =>
      new Map(
        [...threads].map(([bot, list]) => [
          bot,
          list.filter((one) => one.id !== DEFAULT_THREAD),
        ]),
      ),
    [threads],
  );
  const topic =
    threadId === DEFAULT_THREAD
      ? undefined
      : open && topics.get(open.id)?.find((one) => one.id === threadId);
  // A topic that is no longer listed, as one closed, shows the bot's
  // default conversation.
  useEffect(() => {
    if (open && threadId !== DEFAULT_THREAD && threads.has(open.id) && !topic) {
      setThreadId(DEFAULT_THREAD);
    }
  }, [open, threadId, threads, topic]);
  const working = useMemo(
    () =>
      new Set(
        listing.data?.bots
          ?.filter(
            (bot) =>
              stateOf(bot, t, (at) => clock(at, format.time)).kind ===
              "working",
          )
          .map((bot) => bot.name),
      ),
    [listing.data, t, format],
  );
  // With nothing named, the first bot's conversation shows.
  useEffect(() => {
    if (!open && !opened && bots?.[0]) setOpen(bots[0]);
  }, [open, opened, bots]);
  useEffect(() => {
    if (!opened || !all || acted.current === opened) return;
    acted.current = opened;
    const other = all.find(
      (one) => one.kind === "bot" && one.id === opened.participant,
    );
    setMailing(false);
    setReading(false);
    setOpen(other);
    setThreadId(DEFAULT_THREAD);
    setShown(other && opened);
    setMissing(other ? undefined : opened.participant);
  }, [opened, all]);
  // Opens one as the owner chooses, with no message a click named.
  const choose = (one?: Participant, thread = DEFAULT_THREAD) => {
    setShown(undefined);
    setMissing(undefined);
    setOpen(one);
    setThreadId(thread);
  };
  // Opens a topic with the bot, named New topic until it is renamed.
  const create = (bot: Participant) => {
    setCreateFailure(undefined);
    core.createThread(bot.id, t("chat.newTopic")).then(
      (made) => {
        void readThreads().then(() => {
          setMailing(false);
          setReading(false);
          choose(bot, made.id);
        });
      },
      (error) =>
        setCreateFailure(
          t("chat.topicFailed", { bot: bot.name, reason: message(error, t) }),
        ),
    );
  };

  const draftKey = (bot: string) => `${bot}/${threadId}`;
  const draftOf = (id: string) => (next: SetStateAction<string>) =>
    setDrafts((all) => ({
      ...all,
      [id]: typeof next === "function" ? next(all[id] ?? "") : next,
    }));

  const pane = () => {
    if (open && mailing) {
      return (
        <BotInbox
          key={open.id}
          core={core}
          bot={open}
          names={nameOf(all)}
          back={() => setMailing(false)}
        />
      );
    }
    if (open && reading) {
      return (
        <BotConversations
          key={open.id}
          core={core}
          bot={open}
          bots={new Set(bots?.map((one) => one.id))}
          names={nameOf(all)}
          back={() => setReading(false)}
        />
      );
    }
    // A topic whose list could not be read is not the default
    // conversation, so nothing is read from or sent to that.
    const unreadTopic =
      open && threadId !== DEFAULT_THREAD && !topic
        ? unread.get(open.id)
        : undefined;
    if (open && unreadTopic !== undefined) {
      return (
        <p role="alert" className="text-xs text-danger">
          {t("chat.topicUnread", { reason: unreadTopic })}
        </p>
      );
    }
    if (open) {
      return (
        <Conversation
          key={draftKey(open.id)}
          core={core}
          other={open}
          thread={topic || undefined}
          rename={async (title) => {
            if (!topic) return;
            await core.renameThread(topic.id, title);
            await readThreads();
          }}
          close={async () => {
            if (!topic) return;
            await core.closeThread(topic.id);
            await readThreads();
            setThreadId(DEFAULT_THREAD);
          }}
          shown={shown}
          // Unknown until the place has answered once.
          working={listing.data ? working.has(open.id) : undefined}
          draft={drafts[draftKey(open.id)] ?? ""}
          setDraft={draftOf(draftKey(open.id))}
          where={where.get(open.id)}
          engine={open.harness ? engines.get(open.harness) : undefined}
          settings={() => botSettings(open.id)}
          mail={() => setMailing(true)}
          bots={() => setReading(true)}
        />
      );
    }
    if (bots?.length === 0) {
      return (
        <div className="flex items-start">
          <Button onClick={newBot}>{t("chat.newBot")}</Button>
        </div>
      );
    }
    return null;
  };
  return (
    <div className="flex gap-4">
      <ChatList
        bots={bots ?? []}
        topics={topics}
        open={open?.id}
        openThread={threadId}
        working={working}
        where={where}
        choose={(bot, thread) => {
          setMailing(false);
          setReading(false);
          choose(bot, thread);
        }}
        create={create}
      />
      <div className="flex min-w-0 flex-1 flex-col gap-4">
        {missing && (
          <p role="alert" className="text-xs text-danger">
            {t("chat.missing", { name: missing })}
          </p>
        )}
        {[
          whereFailure && t("chat.whereFailed", { reason: whereFailure }),
          enginesFailure && t("chat.enginesFailed", { reason: enginesFailure }),
          listing.failure &&
            t("chat.workingFailed", { reason: listing.failure }),
          threadFailure && t("chat.topicsFailed", { reason: threadFailure }),
        ]
          .filter((line) => line)
          .map((line) => (
            <p key={line} role="alert" className="text-xs text-danger">
              {line}
            </p>
          ))}
        {createFailure && (
          <p role="alert" className="text-xs text-danger">
            {createFailure}
          </p>
        )}
        {failure && (
          <div className="flex flex-col items-start gap-2">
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
  );
}
