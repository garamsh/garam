import type { AssignBot, ErrandBotStatus, ErrandState } from "./model";

// The words the parts of an errand say. The app gives them: each part
// takes `t`, so it stands in an app with or without the Cowork screens.
export type ErrandWord =
  | "assign.action"
  | "assign.given"
  | "assign.find"
  | "assign.list"
  | "assign.noMatch"
  | "assign.off"
  | "assign.engine"
  | "assign.scope"
  | "assign.release"
  | "assign.noBot"
  | "assign.newBot"
  | "assign.blocked"
  | "assign.blockedShort"
  | "assign.current"
  | "assign.unread"
  | "assign.retry"
  | `errand.bot.${ErrandBotStatus}`
  // `{name}` of the bot and `{ga}` after it (`josa.ts`).
  | `errand.state.${ErrandState}`
  // The same to anybody else, naming `{owner}` in one sentence.
  | `errand.others.${ErrandState}`
  | "errand.restart"
  // Starts the bot its owner paused, and goes on with its task.
  | "errand.resume"
  // Why one that no PC took in seven days stopped.
  | "errand.waitedOut"
  // `{name}` of the bot.
  | "errand.answerTo"
  | "errand.send"
  | "errand.tooLong"
  | "errand.botOff"
  | "errand.moved"
  | "errand.failed"
  // `{bot}`, `{ga}` after it, `{owner}` and `{eul}` after them.
  | "errand.wrote"
  | "errand.askedOwner"
  | "errand.read.let"
  | "errand.read.page"
  | "errand.read.untitled"
  // `{names}`.
  | "errand.read.readers"
  | "errand.read.tooMany"
  | "errand.read.organization"
  | "errand.read.link"
  | "errand.read.unnamed"
  | "errand.readers.title"
  | "errand.readers.let"
  | "errand.readers.startOver"
  // `{skill}`.
  | "errand.copy.skill"
  | "errand.copy.instructions"
  // `{count}`.
  | "errand.copy.length"
  | "errand.copy.let"
  // `{bot}` and `{wa}` after it.
  | "errand.handedBack.chat"
  | "errand.handedBack.onPc"
  | "errand.answered.let"
  | "errand.answered.startOver";

export type ErrandT = (
  word: ErrandWord,
  vars?: Record<string, string | number>,
) => string;

// Why a bot cannot be given a task, and why one it has waits.
export const whyUnavailable = (
  { unavailable }: AssignBot,
  t: ErrandT,
): string | undefined => {
  switch (unavailable?.why) {
    case "off":
      return t("assign.off");
    case "engine":
      return t("assign.engine", { engine: unavailable.engine });
    case "pc":
      return unavailable.said;
    default:
      return undefined;
  }
};
