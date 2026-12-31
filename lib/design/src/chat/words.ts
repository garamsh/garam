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
  | "work.stepCountOne"
  | "work.stepsOf"
  | "work.stopped"
  | "work.stopping"
  | "work.waiting"
  | "work.working";

export type Say = (
  word: Word,
  values?: Record<string, string | number>,
) => string;

// The words a card draws (ADR-0432). They are a set of their own, so
// that an app answers them where it mounts cards.
export type CardWord =
  | "card.add"
  | "card.asks"
  | "card.changed"
  | "card.chosen"
  | "card.close"
  | "card.closed"
  | "card.declined"
  | "card.give"
  | "card.gone"
  | "card.needsNewer"
  | "card.notGive"
  | "card.openChat"
  | "card.pick"
  | "card.read"
  | "card.read.close"
  | "card.read.text"
  | "card.send"
  | "card.send.always"
  | "card.send.due"
  | "card.send.hidden"
  | "card.send.move.ask"
  | "card.send.move.assign"
  | "card.send.not"
  | "card.send.option"
  | "card.send.parent"
  | "card.send.link"
  | "card.send.question"
  | "card.send.quote"
  | "card.send.scope.organization"
  | "card.send.scope.recipient"
  | "card.send.showAll"
  | "card.send.thread"
  | "card.send.to"
  | "card.send.unnamed"
  | "card.send.unshown"
  | "card.source.file"
  | "card.source.github"
  | "card.source.own"
  | "card.source.public"
  | "card.unchecked"
  | "card.withdrawn"
  | "card.write"
  | "card.write.back"
  | "card.write.label"
  | "card.write.send";

export type CardSay = (
  word: CardWord,
  values?: Record<string, string | number>,
) => string;
