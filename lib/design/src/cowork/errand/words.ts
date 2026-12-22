import type { ErrandBotStatus, ErrandState } from "./model";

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
  | `errand.bot.${ErrandBotStatus}`
  | `errand.state.${ErrandState}`
  | "errand.restart"
  // `{bot}` and `{owner}`.
  | "errand.wrote"
  | "errand.askedOwner"
  | "errand.read.let"
  | "errand.read.page"
  // `{names}`.
  | "errand.read.readers"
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
  // `{bot}`.
  | "errand.handedBack.chat"
  | "errand.handedBack.onPc"
  | "errand.answered.let"
  | "errand.answered.startOver";

export type ErrandT = (
  word: ErrandWord,
  vars?: Record<string, string | number>,
) => string;
