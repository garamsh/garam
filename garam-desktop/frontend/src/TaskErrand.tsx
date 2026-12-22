import { useCallback, useEffect, useState } from "react";

import type * as document from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import {
  Kind,
  type Participant,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";

import { type AssignBot, AssignMenu } from "./AssignMenu";
import { useT } from "./i18n";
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
// what stands of it, and the button that gives it or takes it back.
// Nothing is drawn where the server says nothing of errands.
export function TaskErrand({
  calls,
  task,
  participants,
  newBot,
  changed,
}: {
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
  const may = !!space && !!task.mayErrand && task.mayErrand !== "not_assignee";
  const [held, setHeld] = useState<document.ErrandBot[]>();
  const [problem, setProblem] = useState<
    ReturnType<typeof refusalKey> | "errand.unread"
  >();
  const [busy, setBusy] = useState(false);
  const read = useCallback(() => {
    answeredInTime(calls.errandBots()).then(setHeld, () =>
      setProblem("errand.unread"),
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

  const botOf = (one: document.ErrandBot): AssignBot => {
    // A bot of this PC is known to it by its name.
    const here = participants.find(
      (p) => p.kind === Kind.KindBot && !!p.harness && p.name === one.name,
    );
    const engine = here?.harness ?? ERRAND_ENGINE;
    return {
      id: one.grn,
      name: one.name,
      face: here?.id,
      line: t(here ? "errand.thisPC" : "errand.otherPC"),
      status:
        one.status === "working" || one.status === "online"
          ? one.status
          : "offline",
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
  // The bot that has the task stands even where garam lists it no more.
  if (errand && held && !bots.some((bot) => bot.id === errand.bot.id))
    bots.push({
      id: errand.bot.id,
      name: errand.bot.name,
      line: "",
      status: "offline",
    });
  const blocked = task.mayErrand !== "yes";

  if (!may && !errand) return null;
  return (
    <div className="mb-4 flex shrink-0 flex-wrap items-center gap-3">
      {may && held && (
        <AssignMenu
          // Where no more may be given, the bot that has it can still
          // be taken back.
          bots={
            blocked ? bots.filter((bot) => bot.id === errand?.bot.id) : bots
          }
          given={errand?.bot.id}
          blocked={blocked && !errand}
          pick={(bot) => {
            if (!busy) pick(bot);
          }}
          release={() => {
            if (!busy) void act(() => calls.releaseErrand(space, task.page));
          }}
          newBot={newBot}
          opened={read}
        />
      )}
      {errand && (
        <span className="text-sm text-muted-foreground">
          {t(`errand.state.${errand.state}` as "errand.state.given", {
            name: errand.bot.name,
          })}
        </span>
      )}
      {problem && (
        <span role="alert" className="text-xs text-destructive">
          {t(problem)}
        </span>
      )}
    </div>
  );
}
