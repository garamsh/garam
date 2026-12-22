import { type Entry, OWNER, TaskState } from "./hub";

// How long a bot on a cluster is waited for before a message is said to
// have no answer, as the console waits.
export const ANSWER_MS = 5 * 60_000;

// The words garam answers a chat to a bot on a cluster with, in the
// bot's name, where the bot gave no answer (garam-server ADR-0364).
export const NOTICES: ReadonlySet<string> = new Set([
  "The bot could not answer this message.",
  "This message was not given to the bot: you may no longer chat with it.",
]);

export type Unanswered = {
  // The owner's messages that got no answer: failed where the hub says
  // its task did, late where the platform's chat holds none.
  marks: Map<string, "failed" | "late">;
  // Whether a bot on a cluster is still waited for.
  waiting: boolean;
  // When the next message waited for turns late.
  next?: number;
};

// Which of the owner's messages in entries, oldest first, have no answer
// at now. A message sent again, in the same words or as a reply to it,
// is marked no more: the later one has its own outcome.
//
// The hub tells each message's task. For a bot on a cluster only the
// chat tells: a reply that names a message answers that one alone, one
// that names none answers everything before it, and a message a later
// one's reply passed by gets none, as the bot's turns are handed out in
// the order they were sent.
export function unanswered(
  entries: Entry[],
  cluster: boolean,
  now: number,
): Unanswered {
  const found: Unanswered = { marks: new Map(), waiting: false };
  const answered = new Set<string>();
  const noticed = new Set<string>();
  const again = new Set<string>();
  const bodies = new Set<string>();
  let answeredAll = false;
  let passed = false;
  for (const entry of [...entries].reverse()) {
    const { id, sender, body, repliedTo } = entry;
    if (sender !== OWNER) {
      if (!repliedTo) answeredAll = true;
      else if (NOTICES.has(body)) noticed.add(repliedTo);
      else answered.add(repliedTo);
      continue;
    }
    const sentAgain = again.has(id) || bodies.has(body);
    bodies.add(body);
    if (repliedTo) again.add(repliedTo);
    const ended = answered.has(id) || noticed.has(id);
    const lost = noticed.has(id) || passed;
    passed ||= ended;
    if (sentAgain) continue;
    if (!cluster) {
      if (entry.task === TaskState.TaskFailed) found.marks.set(id, "failed");
      continue;
    }
    if (answeredAll || answered.has(id)) continue;
    const due = Date.parse(entry.sentAt) + ANSWER_MS;
    if (lost || due <= now) {
      found.marks.set(id, "late");
    } else {
      found.waiting = true;
      found.next = Math.min(found.next ?? due, due);
    }
  }
  return found;
}
