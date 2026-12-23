import { describe, expect, it, vi } from "vitest";

import { held, memoryFiles, refusal } from "../../../testing/files";
import type { FilePort } from "../port";
import { uploadsOf, type SendingFile } from "../upload";

const sending = (
  text: string,
  over: Partial<SendingFile> = {},
): SendingFile => ({
  host: "pg",
  after: "a",
  target: { parent: "pg" },
  blob: new File([text], "note.txt", { lastModified: 1 }),
  who: { person: "me", org: "team" },
  ...over,
});

const done = (port: FilePort, at = 0) =>
  vi.waitFor(() => expect(uploadsOf(port).list()[at]?.state).toBe("done"));
const state = (port: FilePort, want: string) =>
  vi.waitFor(() => expect(uploadsOf(port).list()[0]?.state).toBe(want));

describe("sending a file", () => {
  it("sends each part once, three at a time, and then finishes", async () => {
    const { port, sent } = memoryFiles(2);
    let now = 0;
    let most = 0;
    const put = port.putPart;
    const bytes: string[] = [];
    port.putPart = async (id, n, blob, signal) => {
      most = Math.max(most, ++now);
      bytes[n] = await blob.text();
      await new Promise((r) => setTimeout(r, 5));
      now--;
      await put(id, n, blob, signal);
    };
    uploadsOf(port).add([sending("abcdefghi")]);
    await done(port);
    expect(most).toBe(3);
    expect(bytes).toEqual(["ab", "cd", "ef", "gh", "i"]);
    expect(sent).toHaveLength(5);
    expect(uploadsOf(port).list()[0].file?.page).toBe("page-u1");
  });

  it("sends an empty file with no part", async () => {
    const { port, sent } = memoryFiles();
    uploadsOf(port).add([sending("")]);
    await done(port);
    expect(sent).toEqual([]);
  });

  it("sends only the parts that failed when tried again", async () => {
    const { port, sent } = memoryFiles(2);
    const put = port.putPart;
    let failing = true;
    port.putPart = async (id, n, blob, signal) => {
      if (n === 1 && failing) throw new Error("lost");
      await put(id, n, blob, signal);
    };
    uploadsOf(port).add([sending("abcdef")]);
    await state(port, "failed");
    expect(sent).toEqual(["u1:0", "u1:2"]);
    failing = false;
    uploadsOf(port).retry(uploadsOf(port).list()[0].key);
    await done(port);
    expect(sent).toEqual(["u1:0", "u1:2", "u1:1"]);
  });

  it("goes on after a reload once the same file is chosen", async () => {
    const files = memoryFiles(2);
    const put = files.port.putPart;
    files.port.putPart = async (id, n, blob, signal) => {
      if (n === 2) throw new Error("closed");
      await put(id, n, blob, signal);
    };
    uploadsOf(files.port).add([sending("abcdef")]);
    await state(files.port, "failed");
    files.sent.length = 0;

    // The screens of a new window hold nothing but what the app kept.
    const after: FilePort = { ...files.port, putPart: put };
    uploadsOf(after).add([sending("abcdef")]);
    await done(after);
    expect(files.sent).toEqual(["u1:2"]);
    expect(files.replies.size).toBe(0);
  });

  it("starts again where the kept upload has lapsed", async () => {
    const { port, replies, sent } = memoryFiles(2);
    replies.set("upload/me/team/in/pg/note.txt/4/1", "gone");
    uploadsOf(port).add([sending("abcd")]);
    await done(port);
    expect(sent).toEqual(["u1:0", "u1:1"]);
  });

  it("keeps nothing for a reload while nobody is known to be signed in", async () => {
    const { port, replies } = memoryFiles();
    port.putPart = async () => {
      throw new Error("lost");
    };
    uploadsOf(port).add([sending("abcd", { who: undefined })]);
    await state(port, "failed");
    expect(replies.size).toBe(0);
  });

  it("asks the finish again where its answer was lost, and makes one file", async () => {
    const { port, sent } = memoryFiles();
    const finish = port.finishUpload;
    let lost = true;
    port.finishUpload = async (id) => {
      const made = await finish(id);
      if (lost) throw new Error("no answer");
      return made;
    };
    uploadsOf(port).add([sending("abcd")]);
    await state(port, "failed");
    lost = false;
    uploadsOf(port).retry(uploadsOf(port).list()[0].key);
    await done(port);
    expect(sent).toEqual(["u1:0"]);
    expect(uploadsOf(port).list()[0].file?.page).toBe("page-u1");
  });

  it("says why garam took none", async () => {
    const { port } = memoryFiles();
    port.startUpload = async () => {
      throw refusal("cowork.files_full", { left: 5, returning: 9 });
    };
    uploadsOf(port).add([sending("abcd")]);
    await state(port, "failed");
    expect(uploadsOf(port).list()[0].refusal).toMatchObject({
      code: "cowork.files_full",
      left: 5,
    });
  });

  it("sends one file at a time, the next when one ends", async () => {
    const { port, sent } = memoryFiles();
    uploadsOf(port).add([sending("abcd")]);
    uploadsOf(port).add([
      sending("efgh", { blob: new File(["efgh"], "two.txt") }),
    ]);
    expect(uploadsOf(port).list()[1].state).toBe("waiting");
    await done(port, 1);
    expect(sent).toEqual(["u1:0", "u2:0"]);
  });

  it("does not send the same file twice over", async () => {
    const { port } = memoryFiles();
    uploadsOf(port).add([sending("abcd")]);
    uploadsOf(port).add([sending("abcd")]);
    expect(uploadsOf(port).list()).toHaveLength(1);
  });
});

describe("cancelling", () => {
  it("stops the parts on their way and drops the upload", async () => {
    const { port, uploads, replies } = memoryFiles(2);
    port.putPart = (_id, _n, _blob, signal) =>
      new Promise((_, fail) =>
        signal.addEventListener("abort", () => fail(new Error("aborted"))),
      );
    uploadsOf(port).add([sending("abcdef")]);
    await vi.waitFor(() => expect(uploads.size).toBe(1));
    await new Promise((r) => setTimeout(r, 0));
    uploadsOf(port).cancel(uploadsOf(port).list()[0].key);
    await vi.waitFor(() => expect(uploadsOf(port).list()).toEqual([]));
    expect(uploads.size).toBe(0);
    expect(replies.size).toBe(0);
  });

  it("drops an upload that was still being started", async () => {
    const { port, uploads, sent } = memoryFiles();
    const start = port.startUpload;
    const gate = held();
    const asked = vi.fn();
    port.startUpload = async (what) => {
      asked();
      await gate.promise;
      return start(what);
    };
    uploadsOf(port).add([sending("abcd")]);
    await vi.waitFor(() => expect(asked).toHaveBeenCalled());
    uploadsOf(port).cancel(uploadsOf(port).list()[0].key);
    gate.release();
    await vi.waitFor(() => expect(uploadsOf(port).list()).toEqual([]));
    expect(uploads.size).toBe(0);
    expect(sent).toEqual([]);
  });

  it("keeps the line where garam could not be told, to be cancelled again", async () => {
    const { port, uploads } = memoryFiles();
    port.putPart = async () => {
      throw new Error("lost");
    };
    const cancel = port.cancelUpload;
    let away = true;
    port.cancelUpload = async (id) => {
      if (away) throw new Error("offline");
      await cancel(id);
    };
    uploadsOf(port).add([sending("abcd")]);
    await state(port, "failed");
    const { key } = uploadsOf(port).list()[0];
    uploadsOf(port).cancel(key);
    await state(port, "cancelFailed");
    away = false;
    uploadsOf(port).cancel(key);
    await vi.waitFor(() => expect(uploadsOf(port).list()).toEqual([]));
    expect(uploads.size).toBe(0);
  });
});

describe("a server that takes few parts at once", () => {
  const megabytes = (n: number, name: string) =>
    new File([new Uint8Array(n << 20)], name, { lastModified: 1 });
  const later = (retryAfter: number) =>
    refusal("cowork.pieces_held", { status: 429, retryAfter });

  it("is sent four parts at most, however many files are on their way", async () => {
    const { port, sent } = memoryFiles(4 << 20);
    const put = port.putPart;
    let now = 0;
    let most = 0;
    port.putPart = async (id, n, blob, signal) => {
      most = Math.max(most, ++now);
      await new Promise((r) => setTimeout(r, 5));
      now--;
      await put(id, n, blob, signal);
    };
    uploadsOf(port).add(
      ["a.bin", "b.bin"].map((name) =>
        sending("", {
          blob: megabytes(9, name),
          drawer: true,
          target: { parent: "pg" },
        }),
      ),
    );
    await vi.waitFor(() => expect(uploadsOf(port).list()).toEqual([]));
    expect(sent).toHaveLength(6);
    expect(most).toBe(4);
  });

  it("is sent a part again once the time it asked for has passed", async () => {
    const { port, sent } = memoryFiles(2);
    const put = port.putPart;
    const asked: number[] = [];
    port.putPart = async (id, n, blob, signal) => {
      if (n === 0) {
        asked.push(Date.now());
        if (asked.length < 3) throw later(30);
      }
      await put(id, n, blob, signal);
    };
    uploadsOf(port).add([sending("abcd")]);
    await done(port);
    expect(sent.sort()).toEqual(["u1:0", "u1:1"]);
    expect(asked).toHaveLength(3);
    expect(asked[2] - asked[0]).toBeGreaterThanOrEqual(50);
  });

  it("is waited for ten minutes, and then given up on", async () => {
    vi.useFakeTimers();
    const { port } = memoryFiles();
    const put = vi.fn(async () => {
      throw later(2000);
    });
    port.putPart = put;
    uploadsOf(port).add([sending("ab")]);
    await vi.advanceTimersByTimeAsync(9 * 60_000);
    expect(uploadsOf(port).list()[0].state).toBe("sending");
    await vi.advanceTimersByTimeAsync(2 * 60_000);
    expect(uploadsOf(port).list()[0].state).toBe("failed");
    expect(put).toHaveBeenCalledTimes(301);
    vi.useRealTimers();
  });

  // The server takes a place for the finish as for a part, so a small
  // file's finish is a fifth call where two large ones are on their way.
  it("finishes in one of the four places, among large files", async () => {
    const { port } = memoryFiles(4 << 20);
    let now = 0;
    let turnedAway = 0;
    const taken = async <T>(ms: number, work: () => Promise<T>) => {
      if (now >= 4) {
        turnedAway++;
        throw later(10);
      }
      now++;
      try {
        await new Promise((r) => setTimeout(r, ms));
        return await work();
      } finally {
        now--;
      }
    };
    const put = port.putPart;
    port.putPart = (id, n, blob, signal) =>
      taken(20, () => put(id, n, blob, signal));
    const finish = port.finishUpload;
    port.finishUpload = (id) => taken(1, () => finish(id));
    uploadsOf(port).add(
      [4, 20, 20].map((n) =>
        sending("", {
          blob: megabytes(n, `${n}-${Math.random()}.bin`),
          drawer: true,
          target: { parent: "pg" },
        }),
      ),
    );
    await vi.waitFor(() => expect(uploadsOf(port).list()).toEqual([]), 5000);
    expect(turnedAway).toBe(0);
  });

  it("is asked to finish again where the finish was turned away", async () => {
    const { port } = memoryFiles();
    const asked = vi.fn(port.finishUpload).mockRejectedValueOnce(later(10));
    port.finishUpload = asked;
    uploadsOf(port).add([sending("ab")]);
    await done(port);
    expect(asked).toHaveBeenCalledTimes(2);
  });

  it("can be cancelled while its finish waits", async () => {
    const { port } = memoryFiles();
    const asked = vi.fn(async (): Promise<never> => {
      throw later(60_000);
    });
    port.finishUpload = asked;
    const cancelled = vi.spyOn(port, "cancelUpload");
    uploadsOf(port).add([sending("ab")]);
    await vi.waitFor(() => expect(asked).toHaveBeenCalled());
    await state(port, "sending");
    uploadsOf(port).cancel(uploadsOf(port).list()[0].key);
    await vi.waitFor(() => expect(uploadsOf(port).list()).toEqual([]));
    expect(cancelled).toHaveBeenCalledWith("u1");
  });

  it("is waited for no longer once the upload is cancelled", async () => {
    const { port } = memoryFiles();
    const put = vi.fn(async () => {
      throw later(60_000);
    });
    port.putPart = put;
    const cancelled = vi.spyOn(port, "cancelUpload");
    uploadsOf(port).add([sending("ab")]);
    await vi.waitFor(() => expect(put).toHaveBeenCalled());
    uploadsOf(port).cancel(uploadsOf(port).list()[0].key);
    await vi.waitFor(() => expect(uploadsOf(port).list()).toEqual([]));
    expect(cancelled).toHaveBeenCalledWith("u1");
    expect(put).toHaveBeenCalledTimes(1);
  });
});
