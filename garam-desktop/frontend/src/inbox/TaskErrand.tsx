import type {
  Errand,
  ErrandQuestion,
  ErrandState,
} from "@garam/design/cowork/errand/model";
import {
  type ErrandPort,
  type OwnBot,
  TaskErrand as SharedTaskErrand,
} from "@garam/design/cowork/errand/task-errand";
import type { ErrandT } from "@garam/design/cowork/errand/words";
import { useCallback, useState } from "react";

import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import type { Participant } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";

import { HubAvatar } from "../components/HubAvatar";
import { useFormat, useT } from "../i18n";
import { useBotsHere } from "../lib/platform";
import { ownBot } from "./ownBot";
import { sentWhen } from "../lib/sentWhen";
import { answeredInTime, type TaskCalls, telling } from "../core/tasks";
import { UNABLE } from "../bots/unable";

// Those of them said of a run that is over, which may not stand now.
const ENDED: typeof UNABLE = {
  ...UNABLE,
  paused: "errand.ended.paused",
  keyLimit: "errand.ended.keyLimit",
  usageLimit: "errand.ended.usageLimit",
};

// The shared errand of a task over this app's core and this PC's bots.
export function TaskErrand({
  calls,
  task,
  participants,
  viewer,
  ...screen
}: {
  calls: TaskCalls;
  task: document.Task;
  // This PC's participants, which say what engine its own bots run on.
  participants: readonly Participant[];
  // The person looking, by the id the organization knows them by.
  viewer?: string;
  newBot: () => void;
  changed: () => void;
  // Where the button is drawn.
  buttonAt: HTMLElement | null;
  // Where the box for words to the bot stands.
  answerIn?: HTMLElement | null;
  // Opens a bot's own chat, by its participant's ID.
  openChat?: (participant: string) => void;
}) {
  const botsHere = useBotsHere();
  const t = useT();
  const format = useFormat();
  const space = task.org ?? "";
  // What a call answered stands for the task until the list is read again.
  const [answered, setAnswered] = useState<{
    over: document.Task;
    now: document.Task;
  }>();
  const current = answered?.over === task ? answered.now : task;
  const settle = (work: Promise<document.Task>) =>
    telling(answeredInTime(work)).then((now) => {
      if (now) setAnswered({ over: task, now });
    });
  const bots = useCallback(
    () =>
      answeredInTime(calls.errandBots()).then((all) =>
        all.map((one) => ({
          id: one.grn,
          name: one.name,
          pc: one.pc,
          status: one.status,
          off: one.off,
          unable: one.unable && t(UNABLE[one.unable] ?? "assign.unable.other"),
          paused: one.unable === "paused",
          checking: one.unable === "checking",
          look: one.look,
        })),
      ),
    [calls, t],
  );
  const port: ErrandPort = {
    bots,
    assign: (bot) =>
      settle(
        calls.assignErrand(space, task.page, {
          id: crypto.randomUUID(),
          bot,
          over: current.last.id,
          replaces: current.errand?.id,
        }),
      ),
    release: () =>
      telling(answeredInTime(calls.releaseErrand(space, task.page))),
    answer: (errand, question, draft) =>
      settle(calls.answerErrand(errand, question, draft)),
    restart: (errand, run) => settle(calls.restartErrand(errand, run)),
    resume: (name) => telling(answeredInTime(calls.startBot(name))),
    stopped: (errand, run) =>
      answeredInTime(calls.errandStopped(errand, run)).then(
        (why) => why && t(ENDED[why] ?? "assign.unable.other"),
      ),
    passage: (bot, question) =>
      answeredInTime(calls.errandPassage(space, task.page, bot, question)),
  };
  const own = (name: string): OwnBot | undefined => {
    const one = ownBot(participants, name);
    // A role nobody gave says nothing of the bot.
    return (
      one && {
        id: one.id,
        name: one.name,
        role: one.role !== "assistant" ? one.role : undefined,
        engine: one.harness,
      }
    );
  };
  // The shared parts name their words, which are the app's.
  const words: ErrandT = (word, vars) => t(word as "assign.action", vars);
  const { for: owner, by, at, note } = current.last;
  // Where no bot runs a task is not given from here; what another PC's
  // bot was given still shows.
  if (!botsHere && !current.errand) return null;
  return (
    <SharedTaskErrand
      {...screen}
      port={port}
      errand={current.errand ? errandOf(current.errand) : undefined}
      mayGive={space ? current.mayErrand : undefined}
      viewer={viewer}
      finished={current.status === "done"}
      written={
        owner
          ? {
              by,
              for: owner,
              at: sentWhen(at as string, new Date(), format),
              note,
            }
          : undefined
      }
      own={own}
      face={(id, size, look) => <HubAvatar id={id} size={size} look={look} />}
      t={words}
    />
  );
}

// The errand as the shared screen takes it.
const errandOf = (one: NonNullable<document.Task["errand"]>): Errand => ({
  id: one.id,
  bot: one.bot,
  owner: one.owner,
  state: one.state as ErrandState,
  run: one.run ?? undefined,
  question: one.question ? questionOf(one.question) : undefined,
});

const questionOf = (one: document.ErrandQuestion): ErrandQuestion => ({
  id: one.id,
  kind: one.kind as ErrandQuestion["kind"],
  by: one.by,
  at: Date.parse(one.at as string),
  yours: one.yours,
  text: one.text,
  buttons: (one.buttons ?? undefined) as ErrandQuestion["buttons"],
  pages: one.pages ?? undefined,
  readers: (one.readers ?? undefined) as ErrandQuestion["readers"],
  presses: (one.presses ?? undefined) as ErrandQuestion["presses"],
  skill: one.skill,
  length: one.length,
  handedBack: one.handedBack ?? undefined,
  answer: one.answer as ErrandQuestion["answer"],
});
