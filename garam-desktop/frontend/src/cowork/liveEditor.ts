import * as Y from "yjs";
import { shifted } from "@garam/design/cowork/editor/cursor-place";
import type { PageCursor } from "@garam/design/cowork/port/port";

import { codeOf } from "../lib/message";

// An organization's page or canvas edited live (ADR-0338): the editor's
// Y.Doc holds the body as the `content` Y.Text, every update the person
// makes is pushed, and what other people and bots make is read from the
// node's stream and applied. A stream that was cut, a revision that is
// not the last plus one, and an update the platform refuses are made up
// for by asking the node for what the document lacks, or by taking its
// state again.

// Where another screen of a page is, as its stream tells it.
export interface LiveCursor {
  follow: string;
  cursor: {
    connection: string;
    name: string;
    color: number;
    // Absent once the cursor is gone.
    at: string | null;
  };
}
// The core's calls and events the editor stands on, which a test stands
// in for.
export interface LiveSync {
  update: string | null;
  revision: number;
}
export interface LiveUpdate extends LiveSync {
  follow: string;
}
export interface LiveCalls {
  join: (org: string, id: string) => Promise<LiveSync>;
  push: (org: string, id: string, update: string | null) => Promise<number>;
  catchUp: (
    org: string,
    id: string,
    stateVector: string | null,
  ) => Promise<LiveSync>;
  follow: (org: string, id: string, follow: string) => Promise<void>;
  unfollow: (follow: string) => Promise<void>;
  // Calls handler for each update a follow reads and, where the stream
  // ended, for its end; answers how to stop.
  onUpdate: (handler: (update: LiveUpdate) => void) => () => void;
  onEnded: (handler: (follow: string) => void) => () => void;
  // Where the platform tells the places of a page's screens; a node no
  // screen draws cursors on has neither.
  cursor?: (
    org: string,
    id: string,
    connection: string,
    at: string | null,
  ) => Promise<void>;
  onCursor?: (handler: (said: LiveCursor) => void) => () => void;
}

// The code the core gives an update or a state vector the platform
// refused: the editor takes the node's state again.
export const LIVE_UPDATE = "cowork.live_update";

// Whether the editor's edits reach the platform: "offline" while an
// update waits to be sent or the stream is being opened again, "unsaved"
// once the platform refused it so often that it is no longer tried on
// its own. The edit stays in the editor, and the next one tries again.
export type LiveState = "live" | "offline" | "unsaved";

export interface LiveEditor {
  text: () => string;
  // Makes the body next: the part that differs is the person's edit.
  replace: (next: string) => void;
  // Called with the body as it stands after what others made, and where
  // a position the person holds in the body before it is now.
  onRemote: (
    handler: (text: string, through: (position: number) => number) => void,
  ) => () => void;
  onState: (handler: (state: LiveState) => void) => () => void;
  // Where the person's caret is in body, the page as their screen holds
  // it; null once it is in no line of the page.
  place: (at: number | null, body: string) => void;
  // Called with where the other people are, and the body their
  // positions are in.
  onCursors: (
    handler: (cursors: PageCursor[], body: string) => void,
  ) => () => void;
  // Sends what is not sent yet and stops. It throws, and goes on, where
  // the platform cannot be reached: nothing the person wrote is dropped.
  close: () => Promise<void>;
  // Stops without sending.
  leave: () => Promise<void>;
}

const RETRY = 2000;
const RETRY_UP_TO = 15000;
const REFUSALS = 5;
// A stream that held this long was not one of a run of failures.
const HELD = 60_000;
// A moving caret is told no more often than this, one that stays again
// at this beat, and another's is let go after this long unheard of
// (ADR-0428 of the platform).
const SEND_EVERY = 250;
const BEAT = 10_000;
const UNHEARD = 30_000;

// The status the core says a call was answered with.
const statusOf = (error: unknown) => {
  const { status, cause } = (error ?? {}) as {
    status?: unknown;
    cause?: { status?: unknown };
  };
  return cause?.status ?? status;
};

// Whether the call did not reach the platform, rather than being refused
// by it: the core says so with status 0.
const unreached = (error: unknown) => statusOf(error) === 0;

const bytes = (b64: string | null): Uint8Array =>
  b64 ? Uint8Array.from(atob(b64), (c) => c.charCodeAt(0)) : new Uint8Array();
const base64 = (data: Uint8Array): string => {
  let out = "";
  for (let i = 0; i < data.length; i += 0x8000)
    out += String.fromCharCode(...data.subarray(i, i + 0x8000));
  return btoa(out);
};

// Where a position of the body before a change is after it, from the
// delta the change made.
export const through = (
  delta: { retain?: number; insert?: unknown; delete?: number }[],
  position: number,
): number => {
  let was = 0;
  let now = position;
  for (const op of delta) {
    if (op.retain !== undefined) was += op.retain;
    else if (typeof op.insert === "string") {
      if (was < position) now += op.insert.length;
    } else if (op.delete !== undefined) {
      if (was < position) now -= Math.min(op.delete, position - was);
      was += op.delete;
    }
  }
  return now;
};

// The part of next that differs from was: how much both begin with and
// end with, never between the two halves of a character.
export const difference = (was: string, next: string) => {
  const unit = (s: string, i: number) => s.charCodeAt(i);
  const low = (c: number) => c >= 0xdc00 && c <= 0xdfff;
  const high = (c: number) => c >= 0xd800 && c <= 0xdbff;
  const most = Math.min(was.length, next.length);
  let head = 0;
  while (head < most && unit(was, head) === unit(next, head)) head++;
  if (head > 0 && high(unit(was, head - 1))) head--;
  let tail = 0;
  while (
    tail < most - head &&
    unit(was, was.length - 1 - tail) === unit(next, next.length - 1 - tail)
  )
    tail++;
  if (tail > 0 && low(unit(was, was.length - tail))) tail--;
  return {
    at: head,
    remove: was.length - head - tail,
    insert: next.slice(head, next.length - tail),
  };
};

const REMOTE = Symbol("remote");

export async function openLive(
  calls: LiveCalls,
  org: string,
  id: string,
  wait: (ms: number) => Promise<void> = (ms) =>
    new Promise((done) => setTimeout(done, ms)),
): Promise<LiveEditor> {
  const follow = crypto.randomUUID();
  let doc = new Y.Doc();
  let revision = -1;
  let open = true;
  let following = false;
  let state: LiveState = "live";
  const remote = new Set<
    (text: string, through: (position: number) => number) => void
  >();
  const states = new Set<(state: LiveState) => void>();
  let outbox: Uint8Array[] = [];
  let sending: Promise<void> | undefined;
  // What the stream reads goes through one line, so a catch-up and the
  // updates behind it are applied in the order they came.
  let line: Promise<void> = Promise.resolve();
  const turn = (work: () => Promise<void>) => {
    line = line.then(work, work);
    return line;
  };
  let arrived: LiveUpdate[] | undefined = [];
  // The body as the node last agreed with it: what the person wrote
  // after it is what a rejoin keeps.
  let base = "";

  const setState = (next: LiveState) => {
    if (state === next) return;
    state = next;
    for (const handler of states) handler(next);
  };

  const text = () => doc.getText("content").toString();

  // The person's own caret, as their screen last said it.
  let mine: { at: number; body: string } | null = null;
  // What the platform was last told of it, and when.
  let told: string | null = null;
  let sentAt = -SEND_EVERY;
  let later: ReturnType<typeof setTimeout> | undefined;
  let beat: ReturnType<typeof setInterval> | undefined;
  // Set once the platform has no way to be told.
  let untold = !calls.cursor;

  const position = () => {
    if (!mine) return null;
    const at = shifted(mine.body, text(), mine.at);
    return base64(
      Y.encodeRelativePosition(
        Y.createRelativePositionFromTypeIndex(doc.getText("content"), at),
      ),
    );
  };
  const say = (at: string | null) => {
    told = at;
    sentAt = Date.now();
    // A place that did not arrive is told again at the next beat.
    calls.cursor!(org, id, follow, at).catch((error) => {
      if (statusOf(error) === 404) untold = true;
    });
  };
  // Tells where the caret is, where that is not what was told last.
  const tell = () => {
    if (untold || !open || later !== undefined) return;
    if (position() === told) return;
    const soon = sentAt + SEND_EVERY - Date.now();
    if (soon <= 0) return say(position());
    later = setTimeout(() => {
      later = undefined;
      tell();
    }, soon);
  };

  const others = new Map<
    string,
    LiveCursor["cursor"] & { gone: ReturnType<typeof setTimeout> }
  >();
  const watching = new Set<(cursors: PageCursor[], body: string) => void>();
  // Where a position another sent is in this document, if it can be
  // read at all: what cannot is that screen's fault and is not drawn.
  const indexOf = (at: string): number | undefined => {
    try {
      const found = Y.createAbsolutePositionFromRelativePosition(
        Y.decodeRelativePosition(bytes(at)),
        doc,
      );
      return found?.type === doc.getText("content") ? found.index : undefined;
    } catch {
      return undefined;
    }
  };
  const show = () => {
    if (watching.size === 0) return;
    const cursors: PageCursor[] = [];
    for (const { connection, name, color, at } of others.values()) {
      const index = indexOf(at!);
      if (index !== undefined)
        cursors.push({ id: connection, name, color, at: index });
    }
    for (const handler of watching) handler(cursors, text());
  };
  const forget = (connection: string) => {
    clearTimeout(others.get(connection)?.gone);
    others.delete(connection);
  };
  const hear = ({ cursor }: LiveCursor) => {
    forget(cursor.connection);
    if (cursor.at)
      others.set(cursor.connection, {
        ...cursor,
        gone: setTimeout(() => {
          others.delete(cursor.connection);
          show();
        }, UNHEARD),
      });
    show();
  };

  const attach = (d: Y.Doc) => {
    d.on("update", (update: Uint8Array, origin: unknown) => {
      if (origin === REMOTE) return;
      outbox.push(update);
      void flush();
    });
    d.getText("content").observe((event, tr) => {
      if (tr.origin !== REMOTE) return;
      const delta = event.delta as Parameters<typeof through>[0];
      const now = d.getText("content").toString();
      for (const handler of remote)
        handler(now, (position) => through(delta, position));
      show();
      tell();
    });
  };
  attach(doc);

  const apply = (update: string | null) => {
    Y.applyUpdate(doc, bytes(update), REMOTE);
    if (outbox.length === 0) base = text();
  };

  // The node's state again, in a new document: what the person wrote
  // that the platform refused is let go, and the body they see is the
  // node's.
  const rejoin = async () => {
    const sync = await calls.join(org, id);
    const mine = text();
    const unsent = outbox.length > 0;
    const was = base;
    const change = difference(was, mine);
    const removed = was.slice(change.at, change.at + change.remove);
    doc.destroy();
    outbox = [];
    doc = new Y.Doc();
    attach(doc);
    apply(sync.update);
    revision = sync.revision;
    base = text();
    if (unsent) {
      // What the person wrote since the node last agreed with them goes
      // out again as a new update, over the node's own text.
      const server = doc.getText("content");
      const now = server.toString();
      const head = was.slice(0, change.at);
      const tail = was.slice(change.at + change.remove);
      // Where the edit sits in the node's text: after the text it
      // followed, else before the text it preceded, else at the end.
      const at = now.startsWith(head)
        ? head.length
        : now.endsWith(tail)
          ? now.length - tail.length - removed.length
          : now.length;
      const held = now.slice(at, at + removed.length) === removed;
      doc.transact(() => {
        if (held && removed) server.delete(at, removed.length);
        if (change.insert) server.insert(held ? at : now.length, change.insert);
      });
    }
    const now = text();
    if (now === mine) return;
    for (const handler of remote) handler(now, (position) => position);
  };

  const catchUp = async () => {
    try {
      const sync = await calls.catchUp(
        org,
        id,
        base64(Y.encodeStateVector(doc)),
      );
      apply(sync.update);
      revision = sync.revision;
    } catch (error) {
      if (codeOf(error)?.code !== LIVE_UPDATE) throw error;
      await rejoin();
    }
  };

  const read = async (update: LiveUpdate) => {
    if (!open || update.follow !== follow || revision < 0) return;
    if (update.revision <= revision) return;
    if (update.revision === revision + 1) {
      apply(update.update);
      revision = update.revision;
      return;
    }
    await catchUp();
  };

  // Refusals in a row, and whether a pause before the next try is on.
  let refusals = 0;
  let paused = false;

  // Sends what the person wrote, in as few updates as the document can
  // merge into, one call at a time. Where the platform cannot be reached
  // or refuses it tries again after a pause, a refusal's growing longer
  // until it is given up.
  const flush = (): Promise<void> => {
    if (paused) return Promise.resolve();
    let pause: number | undefined;
    sending ??= (async () => {
      while (open && outbox.length > 0) {
        const batch = outbox;
        const update = batch.length === 1 ? batch[0] : Y.mergeUpdates(batch);
        try {
          await calls.push(org, id, base64(update));
          refusals = 0;
          outbox = outbox.slice(batch.length);
          if (outbox.length === 0) base = text();
        } catch (error) {
          if (unreached(error)) {
            setState("offline");
            pause = RETRY;
            return;
          }
          refusals++;
          if (codeOf(error)?.code === LIVE_UPDATE) {
            try {
              await turn(rejoin);
            } catch {
              setState("offline");
              pause = RETRY;
              return;
            }
            // Taking the node's state again usually answers it at once.
            if (refusals === 1) continue;
          }
          if (refusals >= REFUSALS) setState("unsaved");
          else pause = Math.min(RETRY * 2 ** (refusals - 1), RETRY_UP_TO);
          return;
        }
      }
      if (open && outbox.length === 0) setState("live");
    })().finally(() => {
      sending = undefined;
      if (!open || outbox.length === 0 || refusals >= REFUSALS) return;
      paused = true;
      void wait(pause ?? RETRY).then(() => {
        paused = false;
        return flush();
      });
    });
    return sending;
  };

  // The stream again after it was cut, then what was missed. A fault of
  // the platform's cuts every screen's stream at once, so each waits a
  // time of its own, longer where its streams keep being cut.
  let reconnecting = false;
  let cuts = 0;
  let followedAt = 0;
  const spread = (most: number) => most / 2 + (Math.random() * most) / 2;
  const reconnect = async () => {
    reconnecting = true;
    cuts = Date.now() - followedAt < HELD ? cuts + 1 : 0;
    let pause = Math.min(RETRY * 2 ** cuts, RETRY_UP_TO);
    await wait(spread(pause));
    while (open) {
      try {
        if (!following) {
          await calls.follow(org, id, follow);
          following = true;
          followedAt = Date.now();
        }
        await turn(catchUp);
        if (following) break;
      } catch {
        setState("offline");
        pause = Math.min(pause * 2, RETRY_UP_TO);
        await wait(spread(pause));
      }
    }
    reconnecting = false;
    if (!open) return;
    if (outbox.length === 0) setState("live");
    else if (refusals < REFUSALS) setState("offline");
  };

  const stopUpdates = calls.onUpdate((update) => {
    if (update.follow !== follow) return;
    if (arrived) {
      arrived.push(update);
      return;
    }
    void turn(() => read(update)).catch(() => undefined);
  });
  const stopEnded = calls.onEnded((ended) => {
    if (ended !== follow || !open) return;
    following = false;
    if (!reconnecting) void reconnect();
  });
  const stopCursors = calls.onCursor?.((said) => {
    if (said.follow === follow && open) hear(said);
  });
  const stop = async () => {
    if (told !== null) say(null);
    open = false;
    clearTimeout(later);
    clearInterval(beat);
    for (const connection of others.keys()) forget(connection);
    stopCursors?.();
    stopUpdates();
    stopEnded();
    if (following) await calls.unfollow(follow);
    doc.destroy();
  };

  try {
    await calls.follow(org, id, follow);
    following = true;
    followedAt = Date.now();
    const sync = await calls.join(org, id);
    apply(sync.update);
    revision = sync.revision;
    const early = arrived;
    arrived = undefined;
    for (const update of early) await turn(() => read(update));
  } catch (error) {
    await stop();
    throw error;
  }

  return {
    text,
    replace: (next) => {
      const was = text();
      if (next === was) return;
      if (outbox.length === 0) base = was;
      const { at, remove, insert } = difference(was, next);
      doc.transact(() => {
        const content = doc.getText("content");
        if (remove > 0) content.delete(at, remove);
        if (insert) content.insert(at, insert);
      });
    },
    onRemote: (handler) => {
      remote.add(handler);
      return () => remote.delete(handler);
    },
    onState: (handler) => {
      states.add(handler);
      return () => states.delete(handler);
    },
    place: (at, body) => {
      mine = at === null ? null : { at, body };
      clearInterval(beat);
      beat =
        mine && !untold
          ? setInterval(() => {
              if (!untold) say(position());
            }, BEAT)
          : undefined;
      tell();
    },
    onCursors: (handler) => {
      watching.add(handler);
      show();
      return () => watching.delete(handler);
    },
    close: async () => {
      await sending;
      const batch = outbox;
      if (batch.length > 0) {
        try {
          await calls.push(org, id, base64(Y.mergeUpdates(batch)));
          outbox = outbox.slice(batch.length);
        } catch (error) {
          if (codeOf(error)?.code === LIVE_UPDATE) await turn(rejoin);
          throw error;
        }
      }
      await stop();
    },
    leave: stop,
  };
}
