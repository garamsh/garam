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
import { useCallback } from "react";

import type * as document from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import type { Participant } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";

import { HubAvatar } from "./HubAvatar";
import { useFormat, useT } from "./i18n";
import { ownBot } from "./ownBot";
import { sentWhen } from "./sentWhen";
import { answeredInTime, type TaskCalls } from "./tasks";

// The shared errand of a task over this app's core and this PC's bots.
export function TaskErrand({
  calls,
  task,
  participants,
  ...screen
}: {
  calls: TaskCalls;
  task: document.Task;
  // This PC's participants, which say what engine its own bots run on.
  participants: readonly Participant[];
  newBot: () => void;
  changed: () => void;
  // Where the button is drawn.
  buttonAt: HTMLElement | null;
  // Where the box for words to the bot stands.
  answerIn?: HTMLElement | null;
  // Opens a bot's own chat, by its participant's ID.
  openChat?: (participant: string) => void;
}) {
  const t = useT();
  const format = useFormat();
  const space = task.org ?? "";
  const bots = useCallback(
    () =>
      answeredInTime(calls.errandBots()).then((all) =>
        all.map((one) => ({
          id: one.grn,
          name: one.name,
          pc: one.pc,
          status: one.status,
          off: one.off,
        })),
      ),
    [calls],
  );
  const port: ErrandPort = {
    bots,
    assign: (bot) =>
      answeredInTime(
        calls.assignErrand(space, task.page, {
          id: crypto.randomUUID(),
          bot,
          over: task.last.id,
          replaces: task.errand?.id,
        }),
      ),
    release: () => answeredInTime(calls.releaseErrand(space, task.page)),
    answer: (errand, question, draft) =>
      answeredInTime(calls.answerErrand(errand, question, draft)),
    restart: (errand, run) => answeredInTime(calls.restartErrand(errand, run)),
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
  const { for: owner, by, at, note } = task.last;
  return (
    <SharedTaskErrand
      {...screen}
      port={port}
      errand={task.errand ? errandOf(task.errand) : undefined}
      mayGive={space ? task.mayErrand : undefined}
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
      face={(id, size) => <HubAvatar id={id} size={size} />}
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
  skill: one.skill,
  length: one.length,
  handedBack: one.handedBack ?? undefined,
  answer: one.answer as ErrandQuestion["answer"],
});
