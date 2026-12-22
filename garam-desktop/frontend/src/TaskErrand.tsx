import { inboxHeadAction } from "@garam/design/components/inbox";
import { AssignMenu } from "@garam/design/cowork/errand/assign-menu";
import { ErrandLine } from "@garam/design/cowork/errand/line";
import type { AssignBot, ErrandState } from "@garam/design/cowork/errand/model";
import type { ErrandT } from "@garam/design/cowork/errand/words";
import { useCallback, useEffect, useState } from "react";
import { createPortal } from "react-dom";

import type * as document from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import type { Participant } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";

import { HubAvatar } from "./HubAvatar";
import { useT } from "./i18n";
import { ownBot } from "./ownBot";
import { answeredInTime, type TaskCalls } from "./tasks";

// The engine that does a task given to a bot; the others take none yet.
const ERRAND_ENGINE = "claude-code";
const ENGINES: Record<string, string> = {
  codex: "Codex",
  opencode: "OpenCode",
};

// The bots last picked on this PC, the latest first.
const PICKS = "garam-desktop:errand-picks";
const picked = (): string[] => {
  try {
    const kept: unknown = JSON.parse(localStorage.getItem(PICKS) ?? "[]");
    return Array.isArray(kept) ? (kept as string[]) : [];
  } catch {
    return [];
  }
};
const keepPick = (bot: string) =>
  localStorage.setItem(
    PICKS,
    JSON.stringify(
      [bot, ...picked().filter((one) => one !== bot)].slice(0, 20),
    ),
  );

// What the person is told a refusal by; any other is told as a failure.
const REFUSALS = {
  "cowork.errand_bot_off": "errand.botOff",
  "cowork.errand_live": "errand.moved",
  "cowork.task_moved": "errand.moved",
  "cowork.errand_off": "assign.blocked",
  "cowork.errand_forbidden": "assign.blocked",
} as const;

const refusalKey = (error: unknown) => {
  const code = (error as { code?: string }).code ?? "";
  return REFUSALS[code as keyof typeof REFUSALS] ?? "errand.failed";
};

// An organization's task and the bot of the person's own that does it:
// the button that gives it or takes it back, drawn in the task's head,
// and under the task what stands of it.
// Nothing is drawn where the server says nothing of errands.
export function TaskErrand({
  calls,
  task,
  participants,
  newBot,
  changed,
  buttonAt,
}: {
  // Where the button is drawn.
  buttonAt: HTMLElement | null;
  calls: TaskCalls;
  task: document.Task;
  // This PC's participants, which say what engine its own bots run on.
  participants: readonly Participant[];
  newBot: () => void;
  changed: () => void;
}) {
  const t = useT();
  const space = task.org ?? "";
  const { errand } = task;
  // Only the assignee gives a task, so who may is the errand's owner.
  const may = !!space && !!task.mayErrand && task.mayErrand !== "not_assignee";
  const [held, setHeld] = useState<document.ErrandBot[]>();
  const [problem, setProblem] = useState<ReturnType<typeof refusalKey>>();
  const [unread, setUnread] = useState(false);
  const [busy, setBusy] = useState(false);
  const read = useCallback(() => {
    answeredInTime(calls.errandBots()).then(
      (bots) => {
        setHeld(bots);
        setUnread(false);
      },
      () => setUnread(true),
    );
  }, [calls]);
  useEffect(() => {
    if (may) read();
  }, [may, read]);

  const act = async (call: () => Promise<unknown>) => {
    setBusy(true);
    setProblem(undefined);
    try {
      await answeredInTime(call());
    } catch (error) {
      setProblem(refusalKey(error));
    } finally {
      setBusy(false);
      // Refused or not, the task may stand otherwise now.
      changed();
    }
  };
  const pick = (bot: string) => {
    keepPick(bot);
    void act(() =>
      calls.assignErrand(space, task.page, {
        id: crypto.randomUUID(),
        bot,
        over: task.last.id,
        replaces: errand?.id,
      }),
    );
  };

  // The names garam has for personal bots are the ids of this PC's, so
  // a bot of this PC is shown by its own name and face.
  const here = (name: string) => ownBot(participants, name);
  const botOf = (one: document.ErrandBot): AssignBot => {
    const own = here(one.name);
    // A role nobody gave says nothing of the bot.
    const role = own?.role !== "assistant" ? own?.role : undefined;
    const engine = own?.harness ?? ERRAND_ENGINE;
    return {
      id: one.grn,
      name: own?.name ?? one.name,
      face: own?.id,
      line: role || one.pc || "",
      status:
        one.status === "working" ||
        one.status === "online" ||
        one.status === "offline"
          ? one.status
          : undefined,
      unavailable: one.off
        ? { why: "off" }
        : engine !== ERRAND_ENGINE
          ? { why: "engine", engine: ENGINES[engine] ?? engine }
          : undefined,
    };
  };
  const last = picked();
  const rank = (id: string) => {
    const at = last.indexOf(id);
    return at < 0 ? last.length : at;
  };
  const bots = (held ?? []).map(botOf).sort((a, b) => rank(a.id) - rank(b.id));
  // The bot that has the task stands even where the list lacks it.
  let holder = bots.find((bot) => bot.id === errand?.bot.id);
  if (errand && !holder) {
    // Another's bot may have the id of one of this PC's.
    const own = may ? here(errand.bot.name) : undefined;
    holder = {
      id: errand.bot.id,
      name: own?.name ?? errand.bot.name,
      face: own?.id,
    };
    bots.push(holder);
  }
  const blocked = task.mayErrand !== "yes";

  if (!may && !errand) return null;
  // The shared parts name their words, which are the app's.
  const words: ErrandT = (word, vars) => t(word as "assign.action", vars);
  const face = (id: string, size: number) => <HubAvatar id={id} size={size} />;
  const release = () => void act(() => calls.releaseErrand(space, task.page));
  return (
    <>
      {may &&
        buttonAt &&
        createPortal(
          <AssignMenu
            // Where no more may be given, the bot that has it can still
            // be taken back.
            bots={
              blocked ? bots.filter((bot) => bot.id === errand?.bot.id) : bots
            }
            given={errand?.bot.id}
            blocked={blocked && !errand}
            busy={busy}
            list={unread ? "unread" : held ? undefined : "reading"}
            retry={read}
            className={inboxHeadAction}
            pick={pick}
            release={release}
            newBot={newBot}
            opened={read}
            face={face}
            t={words}
          />,
          buttonAt,
        )}
      {errand && holder && (
        <div className="mt-3 shrink-0">
          <ErrandLine
            errand={{
              id: errand.id,
              bot: { id: errand.bot.id, name: holder.name },
              owner: errand.owner,
              state: errand.state as ErrandState,
            }}
            mine={may}
            status={holder.status}
            // The face is this PC's bot's, where it is one.
            face={(_, size) => face(holder.face ?? holder.id, size)}
            t={words}
          />
        </div>
      )}
      {problem && (
        <p role="alert" className="mt-3 shrink-0 text-xs text-destructive">
          {t(problem)}
        </p>
      )}
    </>
  );
}
