// The shape of each word's data, as words.schema.json writes it. A
// member that is not named is passed over, and null stands nowhere in a
// named one. Limits of a text or a number are for the caller to hold.
import { fromBase64 } from "./bytes";

type Json = Record<string, unknown>;

/** Whether a value has a shape. */
export type Check = (value: unknown) => boolean;

const text: Check = (v) => typeof v === "string";
const int: Check = (v) => Number.isSafeInteger(v);
const flag: Check = (v) => typeof v === "boolean";

function bytes(length?: number): Check {
  return (v) => {
    if (typeof v !== "string") return false;
    try {
      const n = fromBase64(v).length;
      return length === undefined || n === length;
    } catch {
      return false;
    }
  };
}

/** A random ID of 16 bytes, as words write them. */
export const randomId = bytes(16);
const hash = bytes(32);
const binary = bytes();

function list(one: Check): Check {
  return (v) => Array.isArray(v) && v.every(one);
}

// Members that have to be there, members that may be, and a rule over
// the whole.
function object(
  required: Record<string, Check>,
  optional: Record<string, Check> = {},
  together: (o: Json) => boolean = () => true,
): Check {
  return (v) => {
    if (typeof v !== "object" || v === null || Array.isArray(v)) {
      return false;
    }
    const o = v as Json;
    const has = (name: string) => Object.hasOwn(o, name);
    return (
      Object.entries(required).every(([k, c]) => has(k) && c(o[k])) &&
      Object.entries(optional).every(([k, c]) => !has(k) || c(o[k])) &&
      together(o)
    );
  };
}

// Whether a member has something in it: Go's zero value counts as left
// out.
function given(v: unknown): boolean {
  return v !== undefined && v !== "" && v !== 0;
}

// A kind that is not known is a space that is not known, whose name is
// dropped here so that no screen can show it (spec 10.4).
const space = object({ kind: text }, { name: text }, (o) => {
  if (o.kind === "organization") return given(o.name);
  if (o.kind === "personal") return !given(o.name);
  delete o.name;
  return true;
});

const signed = object({ document: binary, signature: binary });

const itemRef = object({ kind: text, id: text });

const bot = object(
  { id: text, name: text, state: text },
  { look: text, space },
);

const chat = object(
  { id: text, title: text, change: int, unread: int },
  {
    bots: list(text),
    archived: flag,
    last: object({ text, at: int }),
  },
);

const fact = object({ name: text, value: text }, { of: text });

const entry = object(
  {
    id: text,
    kind: text,
    bot: text,
    text,
    at: int,
    state: text,
    here: flag,
  },
  {
    chat: text,
    space,
    sender: object({ name: text }),
    title: text,
    textBytes: int,
    buttons: list(object({ const: text }, { title: text, note: text })),
    facts: list(fact),
    digest: text,
    answer: object(
      { action: text, at: int },
      { pick: text, words: text, device: text },
    ),
  },
);

const work = object(
  { id: text, bot: text, state: text },
  {
    chat: text,
    name: text,
    done: int,
    total: int,
    startedAt: int,
    endedAt: int,
    steps: int,
  },
);

// A message, or a line that stands where something stays on the host.
const item = object(
  { place: int, change: int },
  {
    line: text,
    id: text,
    from: text,
    device: text,
    sentId: randomId,
    at: int,
    text,
    textBytes: int,
    repliesTo: text,
    quoted: object({ from: text, text }),
    files: int,
    work,
    card: entry,
    state: text,
  },
  (o) => {
    const message =
      given(o.id) && given(o.from) && given(o.at) && o.text !== undefined;
    return message !== (o.line === "stays_on_host");
  },
);

const step = object(
  { id: text, state: text, startedAt: int },
  {
    parent: text,
    name: text,
    tool: text,
    kind: text,
    title: text,
    command: text,
    output: text,
    outputBytes: int,
    exitCode: int,
    endedAt: int,
  },
);

const approved = object(
  { signature: binary },
  { authenticatorData: binary, clientDataJSON: binary },
);

const viewGet = object({}, { after: int });
const workId = object({ work: text });

/** The data of each word that has any. */
export const DATA = {
  "chat.write": object(
    { text, writtenAt: int },
    { bot: text, chat: text, repliesTo: text },
    (o) => given(o.bot) !== given(o.chat),
  ),
  "chat.take_back": object({ sent: randomId }),
  "card.answer": object(
    { card: text, digest: text, action: text },
    { pick: text, words: text },
    (o) =>
      o.action === "accept"
        ? given(o.pick) !== given(o.words)
        : !given(o.pick) && !given(o.words),
  ),
  erased: object({ number: int }),
  "view.get": viewGet,
  "view.open": viewGet,
  "chat.get": object(
    { chat: text },
    { after: int, before: int, limit: int },
    (o) => o.after === undefined || o.before === undefined,
  ),
  "chat.open": object({ chat: text }, { after: int }),
  "chat.read": object({ chat: text, place: int }),
  "message.get": object({ chat: text, message: text, from: int }),
  "steps.get": object({ work: text }, { after: int }),
  "work.stop": workId,
  "send.open": object({ card: text }),
  "send.answer": object(
    {
      card: text,
      digest: text,
      button: text,
      value: hash,
      approval: approved,
    },
    {},
    (o) => {
      const a = o.approval as Json;
      return (
        (a.authenticatorData === undefined) === (a.clientDataJSON === undefined)
      );
    },
  ),
  receipt: object(
    { outcome: text },
    { reason: text, entry, chat: text, message: text },
    (o) => o.outcome !== "refused" || given(o.reason),
  ),
  news: object(
    { about: text, at: int },
    {
      device: hash,
      bot: text,
      name: text,
      chat: text,
      message: text,
      entry,
      text,
    },
  ),
  "list.confirmed": object({ entry: hash }),
  view: object(
    { number: int, whole: flag, page: int, pages: int, at: int },
    {
      bots: list(bot),
      chats: list(chat),
      entries: list(entry),
      entriesTotal: int,
      works: list(work),
      worksTotal: int,
      have: list(itemRef),
      gone: list(itemRef),
    },
  ),
  "chat.page": object(
    { chat: text, change: int, items: list(item), more: flag },
    { gone: list(text), works: list(work) },
  ),
  "message.part": object({
    chat: text,
    message: text,
    from: int,
    text,
    textBytes: int,
  }),
  steps: object({ work: text, number: int, steps: list(step), more: flag }),
  "work.stopped": workId,
  "send.value": object(
    {
      card: text,
      digest: text,
      value: hash,
      recipient: text,
      text,
      buttons: list(text),
    },
    { recipientSpace: space, facts: list(fact) },
  ),
  "send.result": object({ entry }),
  refused: object({ reason: text }),
  erase: object(
    { items: list(itemRef) },
    { all: flag, keys: flag, undelivered: list(randomId) },
  ),
  letter: object({ bot: text, name: text, to: text, text, outside: flag }),
  names: object({
    revision: int,
    bots: list(object({ id: text, name: text, line: text })),
  }),
  resend: object(
    {},
    { numbers: list(int), oldKey: int, keyDocument: signed },
    (o) =>
      o.numbers !== undefined ||
      (given(o.oldKey) && o.keyDocument !== undefined),
  ),
};
