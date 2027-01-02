import type { Home, MineBot } from "@garam/design/teams/home";
import { type ReactNode, useCallback, useContext } from "react";

import { stateOf, botStateWord, clock } from "../bots/state";
import { LooksContext } from "../components/HubAvatar";
import type { Bot, Core } from "../core/place";
import { workTaskCalls } from "../core/workTasks";
import { FarsContext } from "../far/useFars";
import { farStatus } from "../far/FarFace";
import { useFormat, useT } from "../i18n";
import { useNames } from "../lib/names";
import { usePolled } from "../lib/usePolled";
import { inHand } from "../lib/inHand";
import { namedHere } from "../lib/registeredIds";
import type { Head } from "./Head";

// The states a bot takes work in.
const ONLINE = new Set(["ready", "pausing"]);

// What "People and bots" is given of the desktop: its words, the
// frame's head and the account's own bots, those of its other PCs with
// them.
export function TeamFirst({
  core,
  head,
  bots,
  openBot,
  openFar,
  openBots,
  troubled,
  newBot,
  invite,
  children,
}: {
  core: Core;
  head: Head;
  // The bots of this PC.
  bots: Bot[];
  openBot: (name: string) => void;
  // Opens the chat with a bot of another PC.
  openFar: (id: string) => void;
  // Opens the list of the account's own bots.
  openBots: () => void;
  // The bots could not be read, or this PC is not set up for any: their
  // screen says which, so the way there stays with none listed.
  troubled: boolean;
  newBot?: () => void;
  invite?: () => void;
  children: (home: Home) => ReactNode;
}) {
  const t = useT();
  const format = useFormat();
  const names = useNames(core);
  const fars = useContext(FarsContext);
  // A bot of another PC is drawn with the look that PC says.
  const saved = useContext(LooksContext);
  const looks = new Map([
    ...saved,
    ...fars.bots.map((of) => [of.id, of.bot.Look] as const),
  ]);
  const participants = usePolled(
    useCallback(
      async () => (await core.library?.participants()) ?? [],
      [core.library],
    ),
  );
  const tasks = usePolled(
    useCallback(
      async () =>
        core.tasks ? ((await workTaskCalls.list(false)).tasks ?? []) : [],
      [core.tasks],
    ),
  );
  const registrations = usePolled(
    useCallback(() => core.registrations(), [core]),
  );
  const here = namedHere(registrations.data ?? []);
  const doing = inHand(
    (tasks.data ?? []).map((task) => ({
      ...task,
      assignee: { ...task.assignee, id: here(task.assignee.id) },
    })),
    (task) => task.assignee.bot,
    (title, count) => t("frame.doingMore", { title, count: String(count) }),
  );
  const mine: MineBot[] = [
    ...bots.map((bot) => {
      const { kind } = stateOf(bot, t, (at) => clock(at, format.time));
      return {
        person: {
          id: bot.name,
          name: names(bot.name),
          bot: true,
          status:
            kind === "working"
              ? ("working" as const)
              : ONLINE.has(kind)
                ? ("online" as const)
                : ("offline" as const),
          statusLabel: botStateWord(kind, t),
          about: participants.data?.find((one) => one.id === bot.name)?.role,
          doing: doing.get(bot.name),
        },
        open: () => openBot(bot.name),
      };
    }),
    ...fars.bots.map((of): MineBot => ({
      person: {
        id: of.id,
        name: of.bot.Name,
        bot: true,
        status: farStatus(of),
        statusLabel: of.pc.On
          ? undefined
          : t("far.pcOff", { name: of.pc.Name }),
        about: of.pc.Name,
        doing: doing.get(of.bot.ID),
      },
      open: () => openFar(of.id),
    })),
  ];
  return (
    <LooksContext.Provider value={looks}>
      {children({
        t: (word, values) => t(`frame.${word}`, values),
        header: head,
        mine:
          mine.length || troubled ? { bots: mine, open: openBots } : undefined,
        newBot,
        invite,
      })}
    </LooksContext.Provider>
  );
}
