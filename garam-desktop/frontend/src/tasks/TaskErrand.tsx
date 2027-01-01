import { CoworkProvider } from "@garam/design/cowork/env/env";
import type {
  Errand,
  ErrandQuestion,
  ErrandState,
} from "@garam/design/cowork/errand/model";
import {
  type ErrandPort,
  TaskErrand as SharedTaskErrand,
} from "@garam/design/cowork/errand/task-errand";
import type { ErrandT } from "@garam/design/cowork/errand/words";
import { useCallback, useContext } from "react";

import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import type * as worktask from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/worktask";
import { UNABLE } from "../lib/unable";
import { HubAvatar } from "../components/HubAvatar";
import type { CoworkCore } from "../core/coworkCore";
import { answeredInTime, type TaskCalls, telling } from "../core/tasks";
import { useTaskScreenEnv } from "../cowork/useTaskScreenEnv";
import { useFormat, useT } from "../i18n";
import { AccountsOpener } from "../lib/accountsOpener";
import { sentWhen } from "../lib/sentWhen";

// Those of them said of a run that is over, which may not stand now.
const ENDED: typeof UNABLE = {
  ...UNABLE,
  paused: "errand.ended.paused",
  keyLimit: "errand.ended.keyLimit",
  usageLimit: "errand.ended.usageLimit",
};

// What stands of the bot that does an organization's task for its
// assignee, and what it asks, drawn by the shared parts over this app's
// core. A task is given and taken back by the task screen's own menus.
export function TaskErrand({
  core,
  calls,
  task,
  changed,
  openPage,
}: {
  core: CoworkCore;
  calls: TaskCalls;
  task: worktask.Task;
  changed: () => void;
  openPage: (org: string, page: string) => void;
}) {
  const t = useT();
  const format = useFormat();
  const openAccounts = useContext(AccountsOpener);
  const env = useTaskScreenEnv({
    core,
    space: task.org,
    openCowork: openPage,
    // What a bot writes on a task is drawn as text, with no link in it.
    openLink: () => {},
  });
  const bots = useCallback(
    () =>
      answeredInTime(calls.errandBots()).then((all) =>
        all.map((one) => {
          const signedOut =
            one.unable === "signInNeeded" || one.unable === "signInLost";
          // Its PC is off, so nothing starts until that one is on.
          const away = one.elsewhere && one.status === "offline" && one.pc;
          return {
            id: one.grn,
            name: one.name,
            pc: one.pc,
            status: one.status,
            off: one.off,
            unable: signedOut
              ? t("botWait.signIn")
              : one.unable
                ? t(UNABLE[one.unable] ?? "assign.unable.other")
                : away
                  ? t("botWait.otherPC", { pc: away })
                  : undefined,
            paused: one.unable === "paused",
            checking: one.unable === "checking",
            // Claude Code alone does such a task.
            signIn:
              signedOut && openAccounts
                ? {
                    label: t("botWait.signInButton"),
                    open: () => openAccounts("claude-code"),
                  }
                : undefined,
            look: one.look,
          };
        }),
      ),
    [calls, t, openAccounts],
  );
  const sent = (work: Promise<unknown>) => telling(answeredInTime(work));
  // No button of this part gives or takes back, so neither is called.
  const port: ErrandPort = {
    bots,
    assign: async () => {},
    release: async () => {},
    answer: (errand, question, draft) =>
      sent(calls.answerErrand(errand, question, draft)),
    restart: (errand, run) => sent(calls.restartErrand(errand, run)),
    resume: (name) => sent(calls.startBot(name)),
    stopped: (errand, run) =>
      answeredInTime(calls.errandStopped(errand, run)).then(
        (why) => why && t(ENDED[why] ?? "assign.unable.other"),
      ),
    passage: (bot, question) =>
      answeredInTime(calls.errandPassage(task.org, task.id, bot, question)),
  };
  // The shared parts name their words, which are the app's.
  const words: ErrandT = (word, vars) => t(word as "errand.send", vars);
  const { for: owner, by, at, note } = task.last;
  return (
    <CoworkProvider env={env}>
      <SharedTaskErrand
        port={port}
        errand={task.errand ? errandOf(task.errand) : undefined}
        mayGive={task.mayErrand}
        // Only the assignee has a bot do a task.
        viewer={task.mine ? task.assignee.id : ""}
        finished={task.status === "done"}
        written={
          by && owner
            ? {
                by,
                for: owner,
                at: sentWhen(at as string, new Date(), format),
                note,
              }
            : undefined
        }
        face={(id, size, look) => <HubAvatar id={id} size={size} look={look} />}
        t={words}
        newBot={() => {}}
        changed={changed}
        buttonAt={null}
      />
    </CoworkProvider>
  );
}

// The errand as the shared parts take it.
const errandOf = (one: document.TaskErrand): Errand => ({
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
