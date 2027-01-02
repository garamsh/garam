import type { Work, WorkStep } from "@garam/design/chat/work";
import { useCallback, useEffect, useState } from "react";

import { type Entry, type HubCore, type HubWork, OWNER } from "../core/hub";
import { useFormat, useT } from "../i18n";
import { plainText } from "../components/Markdown";
import { message } from "../lib/message";
import { usePolled } from "../lib/usePolled";
import {
  drawnWork,
  ended,
  listable,
  runs,
  told,
  useSteps,
  useStop,
} from "./works";
import { wokeWords } from "../core/wokeWords";

// How long the place may go unanswered before the work of its bot is
// said to be disconnected (ADR-0417 decision 8).
export const SILENT_AFTER = 15_000;

// One work as the chat's panel opens it, and its steps as far as they
// are read.
export interface ViewedWork {
  work: Work;
  total: number;
  steps?: WorkStep[];
  failure?: string;
}

// What the chat's panel draws of its works.
export interface ChatWorkRecord {
  // The newest first.
  works: Work[];
  viewed?: ViewedWork;
}

// The first line of a message, which names a work its bot did not.
function firstLine(body: string) {
  return plainText(body.split("\n").find((line) => line.trim()) ?? "");
}

function useLasting(holds: boolean, ms: number) {
  const [lasted, setLasted] = useState(false);
  useEffect(() => {
    if (!holds) return;
    const timer = window.setTimeout(() => setLasted(true), ms);
    return () => {
      window.clearTimeout(timer);
      setLasted(false);
    };
  }, [holds, ms]);
  return holds && lasted;
}

// The works of the open chat with a bot: the one it does now with its
// steps, the lines of those that ended, and the panel's record.
export function useChatWork({
  core,
  bot,
  chat = bot,
  entries,
  working,
  viewed,
  changed,
}: {
  core: HubCore;
  bot: string;
  // The chat of the bot's whose works these are.
  chat?: string;
  entries: Entry[];
  // The bot has a task in hand; absent where its place did not answer.
  working: boolean | undefined;
  // The work the panel shows.
  viewed?: string;
  // Told when a stop went, for the lists to be read at once.
  changed: () => void;
}) {
  // A hidden window reads on only while a work runs, to say it ended.
  const [kept] = useState(() => new Map<string, HubWork[]>());
  const read = useCallback(async () => {
    const last = kept.get(chat);
    if (last && !last.some(runs) && document.visibilityState === "hidden")
      return { chat, works: last };
    const read = await core.chatWorks(chat);
    kept.set(chat, read);
    return { chat, works: read };
  }, [core, chat, kept]);
  const { data: held, failure: readFailure, refresh } = usePolled(read);
  const data = held?.chat === chat ? held.works : undefined;
  const works = data ?? [];
  const asked = new Map(
    entries
      .filter((entry) => entry.sender === OWNER)
      .map((entry) => [entry.id, entry]),
  );
  const t = useT();
  const format = useFormat();
  // In the chat itself a work with no name is called by the message.
  const drawn = (work: HubWork): Work => {
    const entry = asked.get(work.message);
    const said = drawnWork(work, entry?.sentAt);
    return {
      ...said,
      name:
        said.name ??
        (entry &&
          (entry.woke
            ? wokeWords(entry.woke, t, format)
            : firstLine(entry.body) || undefined)),
    };
  };
  // A bot that is stopped keeps its task, and does not work on it.
  const running = works.find(
    (work) => runs(work) && told(work) && working !== false,
  );
  // The hub answers a work's steps once the chat was read.
  const chatRead = entries.length > 0;
  const now = useSteps(core, chatRead ? running?.message : undefined, true);
  const other = chatRead && viewed !== running?.message ? viewed : undefined;
  const then = useSteps(core, other, false);
  const disconnected = useLasting(
    !!running && working === undefined,
    SILENT_AFTER,
  );
  const stopping = useCallback(() => {
    refresh();
    changed();
  }, [refresh, changed]);
  const { stop, failure: unstopped } = useStop(core, stopping);
  // Said of the work in hand alone: one that ended has nothing to stop.
  const reason =
    running && unstopped?.id === running.message
      ? message(unstopped.error, t)
      : running?.stopFailure &&
        t(`error.${running.stopFailure}` as Parameters<typeof t>[0]);
  const stopFailure = reason ? t("work.stopFailed", { reason }) : undefined;
  // A read that fails after one that answered keeps what it answered.
  const failure = data ? (now.steps ? undefined : now.failure) : readFailure;

  // An ended work is a line above its answer, or under its message
  // where it has none. One that only ran and answered is left to the
  // line the chat already draws.
  const above = new Map<string, HubWork>();
  const below = new Map<string, HubWork>();
  const lined = new Set<string>();
  for (const work of works) {
    if (!ended(work) || !listable(work)) continue;
    if (work.steps === 0 && work.state === "done") continue;
    if (!asked.has(work.message)) continue;
    lined.add(work.message);
    const answer = entries.findLast(
      (one) => one.sender === bot && one.repliedTo === work.message,
    );
    if (answer) above.set(answer.id, work);
    else below.set(work.message, work);
  }

  const opened = works.find((work) => work.message === viewed);
  const of = opened?.message === running?.message ? now : then;
  const record: ChatWorkRecord = {
    works: works.filter(listable).map(drawn).reverse(),
    viewed: opened && {
      work: drawn(opened),
      total: opened.steps,
      steps: of.steps,
      failure: of.failure,
    },
  };
  return {
    running: running && {
      work: drawn(running),
      total: running.steps,
      steps: now.steps,
    },
    above,
    below,
    lined,
    record,
    drawn,
    disconnected,
    stop,
    stopFailure,
    failure,
    refresh,
  };
}
