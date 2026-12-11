import { describe, expect, it, vi } from "vitest";
import * as Y from "yjs";

import {
  Level,
  type Session,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document/models";
import {
  type DocumentLink,
  type DocumentUpdated,
  syncDocument,
} from "./documentSync";

function base64(bytes: Uint8Array): string {
  return btoa(String.fromCharCode(...bytes));
}

// A hub that merges what each session pushes into its own Y.Doc and
// sends it to every editor, as the core does.
function memoryHub(text = "") {
  const held = new Y.Doc();
  held.getText("content").insert(0, text);
  const watchers = new Set<(u: DocumentUpdated) => void>();
  const send = (u: DocumentUpdated) => watchers.forEach((see) => see(u));
  let sessions = 0;
  const pushed: string[] = [];
  const link: DocumentLink = {
    join: async (id): Promise<Session> => ({
      id: `s${++sessions}`,
      document: id,
      state: base64(Y.encodeStateAsUpdate(held)),
      version: 1,
      level: Level.LevelEdit,
    }),
    push: async (session, update) => {
      pushed.push(session);
      Y.applyUpdate(
        held,
        Uint8Array.from(atob(update), (c) => c.charCodeAt(0)),
      );
      send({ document: "d1", update, session });
    },
    leave: async () => {},
    updates: (see) => {
      watchers.add(see);
      return () => watchers.delete(see);
    },
  };
  return { held, link, send, pushed, watchers };
}

describe("syncDocument", () => {
  it("keeps two editors and the hub in step", async () => {
    const hub = memoryHub("Ship it.");
    const a = await syncDocument(hub.link, "d1", () => {});
    const b = await syncDocument(hub.link, "d1", () => {});
    expect(a.text.toString()).toBe("Ship it.");
    expect(a.level).toBe(Level.LevelEdit);

    a.text.insert(0, "Plan: ");
    b.text.insert(b.text.length, " Friday");
    await a.leave();
    await b.leave();

    expect(hub.held.getText("content").toString()).toBe(
      "Plan: Ship it. Friday",
    );
    expect(hub.pushed).toEqual(["s1", "s2"]);
    expect(hub.watchers.size).toBe(0);
  });

  it("applies what another editor sent while it joined", async () => {
    const hub = memoryHub("abc");
    const other = new Y.Doc();
    Y.applyUpdate(other, Y.encodeStateAsUpdate(hub.held));
    other.getText("content").insert(3, "d");
    const join = hub.link.join;
    hub.link.join = async (id) => {
      const s = await join(id);
      hub.send({
        document: "d1",
        update: base64(Y.encodeStateAsUpdate(other)),
        session: "s9",
      });
      return s;
    };

    const a = await syncDocument(hub.link, "d1", () => {});

    expect(a.text.toString()).toBe("abcd");
  });

  it("sends back nothing the hub sent, and takes nothing of another document", async () => {
    const hub = memoryHub("abc");
    const a = await syncDocument(hub.link, "d1", () => {});
    const other = new Y.Doc();
    other.getText("content").insert(0, "elsewhere");

    hub.send({
      document: "d2",
      update: base64(Y.encodeStateAsUpdate(other)),
      session: "",
    });
    const theHubs = new Y.Doc();
    Y.applyUpdate(theHubs, Y.encodeStateAsUpdate(hub.held));
    theHubs.getText("content").insert(0, "x");
    hub.send({
      document: "d1",
      update: base64(Y.encodeStateAsUpdate(theHubs)),
      session: "",
    });

    expect(a.text.toString()).toBe("xabc");
    expect(hub.pushed).toEqual([]);
  });

  it("tells the editor when the hub refuses a push", async () => {
    const hub = memoryHub("abc");
    const refused = new Error("send the whole document again");
    hub.link.push = vi.fn().mockRejectedValue(refused);
    const failed = vi.fn();
    const a = await syncDocument(hub.link, "d1", failed);

    a.text.insert(0, "x");
    await a.leave();

    expect(failed).toHaveBeenCalledWith(refused);
  });
});
