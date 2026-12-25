// The words what a bot does is drawn in. Each app answers every one of
// them from its own messages files.
export type Word =
  | "step.command"
  | "step.create"
  | "step.edit"
  | "step.fetch"
  | "step.read"
  | "step.search"
  | "step.skill"
  | "step.subagent"
  | "step.webSearch"
  | "work.cancelled"
  | "work.disconnected"
  | "work.done"
  | "work.earlier"
  | "work.endedAt"
  | "work.exit"
  | "work.failed"
  | "work.hours"
  | "work.minutes"
  | "work.more"
  | "work.omitted"
  | "work.output"
  | "work.outputAtEnd"
  | "work.outputGone"
  | "work.progress"
  | "work.quiet"
  | "work.record"
  | "work.running"
  | "work.seconds"
  | "work.stepCount"
  | "work.stepsOf"
  | "work.stopped"
  | "work.stopping"
  | "work.waiting"
  | "work.working";

export type Say = (
  word: Word,
  values?: Record<string, string | number>,
) => string;
