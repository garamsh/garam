import { type Entry, OWNER, TaskState } from "../core/hub";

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
  // The owner's messages that have no answer: failed where the hub says
  // its task did, lost where none is coming, and late where one still
  // may after ANSWER_MS. A late one is queued where a newer message is
  // waited for too.
  marks: Map<string, "failed" | "lost" | "late" | "queued">;
  // Whether a bot on a cluster is still waited for.
  waiting: boolean;
  // When the next message waited for turns late.
  next?: number;
};

// Which of the owner's messages in entries, oldest first, have no answer
// at now. A message sent again, which the later one names as the message
// it replies to and repeats, is marked no more: the later one has its
// own outcome. A later one that only quotes it changes nothing.
//
// The hub tells each message's task. For a bot on a cluster only the
// chat tells: each of its answers names its message, and its turns are
// handed out in the order the messages were sent, so a message a later
// one's reply passed by gets none. Only that and garam's notice say
// that no answer is coming.
export function unanswered(
  entries: Entry[],
  cluster: boolean,
  now: number,
): Unanswered {
  const found: Unanswered = { marks: new Map(), waiting: false };
  const answered = new Set<string>();
  const noticed = new Set<string>();
  const again = new Set<string>();
  const said = new Map(entries.map((entry) => [entry.id, entry]));
  let passed = false;
  let newest = true;
  for (const entry of [...entries].reverse()) {
    const { id, sender, body, repliedTo } = entry;
    if (sender !== OWNER) {
      if (NOTICES.has(body)) noticed.add(repliedTo);
      else answered.add(repliedTo);
      continue;
    }
    const sentAgain = again.has(id);
    // A reply in the same words says the message again; any other one
    // quotes it.
    const first = said.get(repliedTo);
    if (first?.sender === OWNER && first.body === body) again.add(repliedTo);
    const ended = answered.has(id) || noticed.has(id);
    const lost = noticed.has(id) || passed;
    passed ||= ended;
    if (sentAgain) continue;
    if (!cluster) {
      if (entry.task === TaskState.TaskFailed) found.marks.set(id, "failed");
      continue;
    }
    if (answered.has(id)) continue;
    if (lost) {
      found.marks.set(id, "lost");
      continue;
    }
    const due = Date.parse(entry.sentAt) + ANSWER_MS;
    if (due <= now) {
      found.marks.set(id, newest ? "late" : "queued");
    } else {
      found.waiting = true;
      found.next = Math.min(found.next ?? due, due);
    }
    newest = false;
  }
  return found;
}
