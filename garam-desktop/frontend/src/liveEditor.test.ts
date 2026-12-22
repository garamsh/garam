import * as Y from "yjs";
import { describe, expect, it } from "vitest";

import {
  difference,
  LIVE_UPDATE,
  type LiveCalls,
  type LiveUpdate,
  openLive,
  through,
} from "./liveEditor";

const b64 = (d: Uint8Array) => btoa(String.fromCharCode(...d));
const raw = (s: string | null) =>
  s ? Uint8Array.from(atob(s), (c) => c.charCodeAt(0)) : new Uint8Array();

// A platform holding one node as Yjs state, as many editors see it: a
// push is kept at the next revision and read by every other follow.
class Platform {
  doc = new Y.Doc();
  revision = 0;
  follows = new Map<string, (u: LiveUpdate) => void>();
  ended = new Set<(f: string) => void>();
  cut = false;
  refuse = false;
  handler: (u: LiveUpdate) => void = () => undefined;

  constructor(text = "") {
    this.doc.getText("content").insert(0, text);
  }
  text = () => this.doc.getText("content").toString();
  keep(update: Uint8Array, from?: string) {
    Y.applyUpdate(this.doc, update);
    this.revision++;
    for (const [follow, send] of this.follows)
      if (follow !== from && !this.cut)
        send({ follow, update: b64(update), revision: this.revision });
  }
  // A bot's whole write: one update replacing the text.
  botWrites(text: string) {
    const seen = Y.encodeStateVector(this.doc);
    this.doc.transact(() => {
      const c = this.doc.getText("content");
      c.delete(0, c.length);
      c.insert(0, text);
    });
    this.revision++;
    const update = Y.encodeStateAsUpdate(this.doc, seen);
    for (const [follow, send] of this.follows)
      if (!this.cut)
        send({ follow, update: b64(update), revision: this.revision });
  }
  calls(): LiveCalls {
    let mine = "";
    return {
      join: async () => ({
        update: b64(Y.encodeStateAsUpdate(this.doc)),
        revision: this.revision,
      }),
      push: async (_o, _i, update) => {
        if (this.refuse) {
          const e = new Error("refused", { cause: { code: LIVE_UPDATE } });
          this.refuse = false;
          throw e;
        }
        this.keep(raw(update), mine);
        return this.revision;
      },
      catchUp: async (_o, _i, vector) => ({
        update: b64(Y.encodeStateAsUpdate(this.doc, raw(vector))),
        revision: this.revision,
      }),
      follow: async (_o, _i, follow) => {
        mine = follow;
        this.follows.set(follow, this.handler);
      },
      unfollow: async (follow) => void this.follows.delete(follow),
      onUpdate: (handler) => {
        this.handler = handler;
        return () => undefined;
      },
      onEnded: (handler) => {
        this.ended.add(handler);
        return () => this.ended.delete(handler);
      },
    };
  }
}

const settle = () => new Promise((done) => setTimeout(done, 20));
const quick = () => Promise.resolve();

describe("live editing", () => {
  it("keeps both of two people's edits to the same paragraph", async () => {
    const platform = new Platform("one two three");
    const a = await openLive(platform.calls(), "acme", "p", quick);
    const b = await openLive(platform.calls(), "acme", "p", quick);

    a.replace("ONE one two three");
    b.replace("one two three!");
    await settle();

    expect(platform.text()).toBe("ONE one two three!");
    expect(a.text()).toBe("ONE one two three!");
    expect(b.text()).toBe("ONE one two three!");
    await a.close();
    await b.close();
  });

  it("keeps a person's edit and a bot's whole write", async () => {
    const platform = new Platform("hello");
    const a = await openLive(platform.calls(), "acme", "p", quick);

    a.replace("hello world");
    await settle();
    platform.botWrites("hello world\n\nby the bot");
    await settle();
    a.replace("hello world\n\nby the bot, and me");
    await settle();

    expect(platform.text()).toBe("hello world\n\nby the bot, and me");
    expect(a.text()).toBe(platform.text());
    await a.close();
  });

  it("receives what it missed once a cut stream is open again", async () => {
    const platform = new Platform("a");
    const a = await openLive(platform.calls(), "acme", "p", quick);
    const states: string[] = [];
    a.onState((s) => states.push(s));

    platform.cut = true;
    platform.botWrites("a then b");
    platform.botWrites("a then b then c");
    for (const ended of platform.ended) ended([...platform.follows.keys()][0]);
    await settle();

    expect(a.text()).toBe("a then b then c");
    await a.close();
  });

  it("catches up where a revision skips one", async () => {
    const platform = new Platform("x");
    const a = await openLive(platform.calls(), "acme", "p", quick);

    platform.cut = true;
    platform.botWrites("x1");
    platform.cut = false;
    platform.botWrites("x12");
    await settle();

    expect(a.text()).toBe("x12");
    await a.close();
  });

  it("keeps an edit the platform refused and sends it again after joining", async () => {
    const platform = new Platform("base");
    const a = await openLive(platform.calls(), "acme", "p", quick);

    platform.refuse = true;
    a.replace("base mine");
    await settle();

    expect(a.text()).toBe("base mine");
    expect(platform.text()).toBe("base mine");
    await a.close();
  });

  it("keeps the node's own edits when it joins again beside the person's", async () => {
    const platform = new Platform("base");
    const a = await openLive(platform.calls(), "acme", "p", quick);

    platform.cut = true;
    platform.botWrites("bot base");
    platform.refuse = true;
    a.replace("base mine");
    await settle();

    expect(a.text()).toBe("bot base mine");
    expect(platform.text()).toBe("bot base mine");
    await a.close();
  });

  it("follows before it joins, so an update between them is not lost", async () => {
    const platform = new Platform("s");
    const calls = platform.calls();
    const order: string[] = [];
    const join = calls.join;
    calls.join = async (o, i) => {
      order.push("join");
      return join(o, i);
    };
    const follow = calls.follow;
    calls.follow = async (o, i, f) => {
      order.push("follow");
      return follow(o, i, f);
    };

    const a = await openLive(calls, "acme", "p", quick);

    expect(order).toEqual(["follow", "join"]);
    await a.close();
  });
});

// A platform that refuses every push, and the pauses the editor asked
// for, each over at once.
const refusing = async (cause: object) => {
  const platform = new Platform("base");
  const calls = platform.calls();
  const keep = calls.push;
  const said = { refuse: true, pushes: 0 };
  calls.push = async (o, i, update) => {
    said.pushes++;
    if (said.refuse) throw new Error("refused", { cause });
    return keep(o, i, update);
  };
  const pauses: number[] = [];
  const editor = await openLive(calls, "acme", "p", (ms) => {
    pauses.push(ms);
    return Promise.resolve();
  });
  const states: string[] = [];
  editor.onState((state) => states.push(state));
  return { platform, said, pauses, states, editor };
};

describe("a push the platform goes on refusing", () => {
  it.each([
    ["as an update it cannot apply", { code: LIVE_UPDATE }],
    ["for what it would leave", {}],
  ])("%s is given up after a few longer pauses", async (_, cause) => {
    const { platform, said, pauses, states, editor } = await refusing(cause);

    editor.replace("base and mine");
    await settle();

    expect(said.pushes).toBe(5);
    expect(pauses.every((ms, i) => i === 0 || ms > pauses[i - 1])).toBe(true);
    expect(states.at(-1)).toBe("unsaved");
    expect(editor.text()).toBe("base and mine");

    said.refuse = false;
    editor.replace("base and mine!");
    await settle();

    expect(platform.text()).toBe("base and mine!");
    expect(states.at(-1)).toBe("live");
    await editor.close();
  });
});

describe("difference", () => {
  it("names the part that changed, never splitting a pair", () => {
    expect(difference("abc", "abXc")).toEqual({
      at: 2,
      remove: 0,
      insert: "X",
    });
    expect(difference("a😀b", "a😁b")).toEqual({
      at: 1,
      remove: 2,
      insert: "😁",
    });
  });
  it("moves a position through a change", () => {
    expect(through([{ insert: "xx" }, { retain: 5 }], 3)).toBe(5);
    expect(through([{ retain: 2 }, { delete: 2 }], 3)).toBe(2);
  });
});
