import { fillHands } from "../../hooks/use-handed";
import { useCallback, useSyncExternalStore } from "react";

import type {
  FileAbout,
  FilePort,
  FileRefusal,
  Upload,
  UploadTarget,
} from "./port";

// The parts of one file sent at once.
const AT_ONCE = 3;
// The parts sent at once over every upload: the server takes no more
// from one person, however many files they are of.
const PARTS_AT_ONCE = 4;
// How long one call is waited for while the server keeps asking for it
// later, before it is said to have failed: another tab of the person's
// may hold the places while it sends a large file.
const LATER = 10 * 60_000;
// The files sent at once into a folder (ADR-0388 decision 6); into a
// body they go one by one, so their lines stand in the order chosen.
const FOLDER_AT_ONCE = 3;

export type SendingState =
  | "waiting"
  | "sending"
  // Every part is kept and the file is being made: too late to cancel.
  | "finishing"
  | "cancelling"
  | "failed"
  | "cancelFailed"
  | "done";

// One file on its way, as its line shows it. The line exists only here
// until the file is kept (ADR-0387 decision 1).
export interface Sending {
  key: string;
  // The page whose screen shows the line.
  host: string;
  // The line it was put after, or none for the start of the body.
  after: string | null;
  target: UploadTarget;
  name: string;
  size: number;
  state: SendingState;
  sent: number;
  // The room left, once garam has said it.
  room?: number;
  refusal?: FileRefusal;
  // Set once done.
  file?: FileAbout;
  // A file of a folder: no line of its words names it.
  folder: boolean;
}

interface Job extends Sending {
  blob: File;
  // Where the upload's ID is kept, to go on after a reload.
  keep?: string;
  upload?: string;
  abort: AbortController;
  // The files sent into a folder with this one, and its place among
  // them.
  batch?: { of: Batch; at: number };
}

export interface SendingFile {
  host: string;
  after: string | null;
  target: UploadTarget;
  blob: File;
  folder?: boolean;
  // Names the signed-in person and organization; without it an upload
  // does not survive a reload.
  who?: { person: string; org: string };
}

// The files let go on a folder together: the pages they made, by the
// order they were chosen in, and those pages in the order they are in as
// far as the sending knows: as made, then as moved.
interface Batch {
  folder: string;
  made: (string | undefined)[];
  stand: string[];
  // What the folder held when they were let go.
  older: Promise<string[]>;
  // The pages whose place has been seen to; they are not moved again.
  placed: Set<string>;
  // One file of the batch is finished at a time, so that `stand` is the
  // order the pages were made in.
  finishing: Promise<unknown>;
}

// For each number, the length of the longest rising run ending at it.
function runs(values: number[]): number[] {
  const ends: number[] = [];
  return values.map((value) => {
    let low = 0;
    let high = ends.length;
    while (low < high) {
      const mid = (low + high) >> 1;
      if (ends[mid] < value) low = mid + 1;
      else high = mid;
    }
    ends[low] = value;
    return low + 1;
  });
}

// The pages of `expected` that a person surely did not take elsewhere:
// those in every longest run of them still in that order in `now`. Where
// two pages changed places, nothing says which one was moved, and both
// are left alone.
function inOrder(expected: string[], now: string[]): Set<string> {
  const at = new Map(now.map((page, i) => [page, i]));
  const here = expected.filter((page) => at.has(page));
  const places = here.map((page) => at.get(page)!);
  const upTo = runs(places);
  const from = runs(places.map((place) => -place).reverse()).reverse();
  const longest = Math.max(0, ...upTo);
  const onOne = here.map((_, i) => upTo[i] + from[i] - 1 === longest);
  const rivals = new Map<number, number>();
  upTo.forEach((length, i) => {
    if (onOne[i]) rivals.set(length, (rivals.get(length) ?? 0) + 1);
  });
  return new Set(here.filter((_, i) => onOne[i] && rivals.get(upTo[i]) === 1));
}

// The next move that puts a page made where it was chosen to be, among
// the pages of the folder as it stands `now`. A page no longer there, or
// one a person took elsewhere, is left alone, and so is every page seen
// to before. `stand` and `placed` are left as the move puts them.
export function nextMove(
  chosen: string[],
  older: string[],
  stand: string[],
  now: string[],
  placed: Set<string>,
): { page: string; after: string } | undefined {
  const made = new Set(stand);
  const kept = inOrder(
    [...older.filter((page) => !made.has(page)), ...stand],
    now,
  );
  const settled = (page: string) => placed.has(page) && kept.has(page);
  for (const [at, page] of chosen.entries()) {
    if (placed.has(page)) continue;
    placed.add(page);
    if (!kept.has(page)) continue;
    const before = chosen.slice(0, at).filter(settled).pop();
    const next = chosen.slice(at + 1).find(settled);
    const i = now.indexOf(page);
    const early = before !== undefined && now.indexOf(before) > i;
    const late = next !== undefined && now.indexOf(next) < i;
    if (!early && !late) continue;
    // With none chosen before it, it goes ahead of the next one, first
    // in the folder where that one is.
    const after = before ?? now[now.indexOf(next!) - 1] ?? "";
    stand.splice(stand.indexOf(page), 1);
    stand.splice(
      before ? stand.indexOf(before) + 1 : stand.indexOf(next!),
      0,
      page,
    );
    return { page, after };
  }
  return undefined;
}

// A file that is neither made nor waiting for a person.
const MOVING: SendingState[] = [
  "waiting",
  "sending",
  "finishing",
  "cancelling",
];

let sendingParts = 0;
const turns: (() => void)[] = [];

// Answers true once one of the PARTS_AT_ONCE places is the caller's, and
// false once `signal` aborts first.
function turn(signal: AbortSignal): Promise<boolean> {
  if (signal.aborted) return Promise.resolve(false);
  if (sendingParts < PARTS_AT_ONCE) {
    sendingParts++;
    return Promise.resolve(true);
  }
  return new Promise((resolve) => {
    const take = () => {
      signal.removeEventListener("abort", leave);
      sendingParts++;
      resolve(true);
    };
    const leave = () => {
      turns.splice(turns.indexOf(take), 1);
      resolve(false);
    };
    turns.push(take);
    signal.addEventListener("abort", leave, { once: true });
  });
}

function yieldTurn() {
  sendingParts--;
  turns.shift()?.();
}

// Settles once `signal` aborts.
const aborted = (signal: AbortSignal) =>
  new Promise<undefined>((resolve) => {
    if (signal.aborted) resolve(undefined);
    else
      signal.addEventListener("abort", () => resolve(undefined), {
        once: true,
      });
  });

// Over after `ms`, or as soon as `signal` aborts.
function pause(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const over = () => {
      clearTimeout(timer);
      signal.removeEventListener("abort", over);
      resolve();
    };
    const timer = setTimeout(over, ms);
    signal.addEventListener("abort", over, { once: true });
    if (signal.aborted) over();
  });
}

// Makes a call that takes one of the places, waiting where the server
// says to make it later. `waiting` is told before each such wait.
// Answers undefined once `signal` aborts before the call is made.
async function inTurn<T>(
  signal: AbortSignal,
  call: () => Promise<T>,
  waiting?: () => void,
): Promise<{ made: T } | undefined> {
  for (let waited = 0; ;) {
    if (!(await turn(signal))) return undefined;
    let wait: number;
    try {
      return { made: await call() };
    } catch (e) {
      const after = (e as FileRefusal | null)?.retryAfter;
      if (after === undefined || waited >= LATER) throw e;
      wait = after;
    } finally {
      yieldTurn();
    }
    waiting?.();
    await pause(wait, signal);
    waited += wait;
  }
}

const unknown = (e: unknown) =>
  (e as FileRefusal | null)?.code === "cowork.upload_unknown";

export interface Uploads {
  list(): readonly Sending[];
  subscribe(listener: () => void): () => void;
  add(files: SendingFile[]): void;
  retry(key: string): void;
  cancel(key: string): void;
  // Takes a done line away, once what it made is on the page.
  drop(key: string): void;
  // As drop, where what it made stands on the line `line`: the files put
  // after the same one and chosen later go after that.
  placed(key: string, line: string): void;
}

function uploads(port: FilePort): Uploads {
  const jobs: Job[] = [];
  const listeners = new Set<() => void>();
  let shown: readonly Sending[] = [];
  let count = 0;
  // One folder's order is mended at a time: a move is over before the
  // next is asked for.
  let mending = Promise.resolve();

  // The window asks before it is closed while a file is on its way.
  const ask = (e: BeforeUnloadEvent) => e.preventDefault();
  const notify = () => {
    // Where there is no window, as in a test without one, nothing closes.
    const moving = jobs.some((job) => MOVING.includes(job.state));
    fillHands(jobs, moving);
    if (moving) globalThis.addEventListener?.("beforeunload", ask);
    else globalThis.removeEventListener?.("beforeunload", ask);
    shown = jobs.map((job) => ({ ...job }));
    for (const listener of listeners) listener();
  };
  const set = (job: Job, patch: Partial<Job>) => {
    Object.assign(job, patch);
    notify();
  };
  const remove = (job: Job) => {
    const at = jobs.indexOf(job);
    if (at >= 0) jobs.splice(at, 1);
    notify();
  };
  // Once none of the files let go together is on its way, mends their
  // order and takes the lines of those made. It waits on no screen: the
  // folder may be closed (ADR-0388 decision 6).
  const settle = (batch: Batch) => {
    mending = mending.then(async () => {
      const of = jobs.filter((j) => j.batch?.of === batch);
      if (of.some((j) => MOVING.includes(j.state))) return;
      await mend(batch);
      for (const job of of) if (job.state === "done") remove(job);
    });
  };
  // The folder is read again before each move: a person may have moved
  // its files meanwhile.
  const mend = async (batch: Batch) => {
    const chosen = batch.made.filter((page) => page !== undefined);
    const older = await batch.older;
    while (chosen.some((page) => !batch.placed.has(page))) {
      // Where the folder cannot be read, nothing is moved.
      const now = await port.listChildren(batch.folder).catch(() => []);
      const move = nextMove(chosen, older, batch.stand, now, batch.placed);
      if (!move) return;
      // A move refused leaves that page where it was made.
      await port.movePage(move.page, batch.folder, move.after).catch(() => {});
    }
  };

  // The files of a folder's batch are made one after another; their
  // parts still go together. Answers undefined where the upload was
  // cancelled while the finish waited for its turn.
  const finish = (job: Job): Promise<FileAbout | undefined> => {
    const ask = async () => {
      const asked = await inTurn(
        job.abort.signal,
        () => {
          // Too late to cancel only while garam is making the file.
          set(job, { state: "finishing", sent: job.size });
          return port.finishUpload(job.upload!);
        },
        () => set(job, { state: "sending" }),
      );
      if (asked && job.batch) {
        job.batch.of.made[job.batch.at] = asked.made.page;
        job.batch.of.stand.push(asked.made.page);
      }
      return asked?.made;
    };
    if (!job.batch) return ask();
    const made = job.batch.of.finishing.then(ask);
    job.batch.of.finishing = made.catch(() => {});
    // One cancelled while the others are finished does not wait for them.
    return Promise.race([
      made,
      aborted(job.abort.signal).then(() =>
        job.state === "finishing" ? made : undefined,
      ),
    ]);
  };

  const forget = async (job: Job) => {
    if (job.keep) await port.dropReply(job.keep);
  };

  const cancelKept = async (job: Job) => {
    try {
      const id = job.upload ?? (job.keep ? await port.readReply(job.keep) : "");
      if (id) await port.cancelUpload(id);
    } catch (e) {
      if (!unknown(e)) {
        set(job, { state: "cancelFailed", refusal: e as FileRefusal });
        return;
      }
    }
    await forget(job);
    remove(job);
    if (job.batch) settle(job.batch.of);
  };

  // The upload kept for this file, or a new one.
  const open = async (job: Job): Promise<Upload> => {
    const kept =
      job.upload ?? (job.keep ? await port.readReply(job.keep) : undefined);
    if (kept) {
      try {
        const upload = await port.getUpload(kept);
        if (upload.size === job.size) return upload;
      } catch (e) {
        if (!unknown(e)) throw e;
      }
      job.upload = undefined;
    }
    const upload = await port.startUpload({
      name: job.name,
      size: job.size,
      target: job.target,
    });
    if (job.keep) await port.keepReply(job.keep, upload.id);
    return upload;
  };

  const sendParts = async (job: Job, upload: Upload) => {
    const { partSize, id } = upload;
    const bytesOf = (n: number) =>
      job.blob.slice(n * partSize, Math.min(job.size, (n + 1) * partSize));
    const kept = new Set(upload.parts);
    const left: number[] = [];
    let sent = 0;
    for (let n = 0; n < Math.ceil(job.size / partSize); n++) {
      if (kept.has(n)) sent += bytesOf(n).size;
      else left.push(n);
    }
    set(job, { sent });
    let refused: unknown;
    const next = async () => {
      while (left.length && !refused && !job.abort.signal.aborted) {
        const n = left.shift()!;
        const bytes = bytesOf(n);
        try {
          const sentIt = await inTurn(job.abort.signal, () =>
            port.putPart(id, n, bytes, job.abort.signal),
          );
          if (sentIt) set(job, { sent: job.sent + bytes.size });
        } catch (e) {
          // The parts already on their way are let finish, so that a
          // second try sends the failed ones alone.
          refused ??= e;
        }
      }
    };
    await Promise.all(Array.from({ length: AT_ONCE }, next));
    if (refused) throw refused;
  };

  const send = async (job: Job) => {
    const gone = () => job.abort.signal.aborted;
    try {
      // Every part was kept and only the answer of the finish was lost:
      // asking again makes no second file.
      let whole = job.upload !== undefined && job.sent === job.size;
      for (;;) {
        if (!whole) {
          const room = await port.room();
          if (!room.usable)
            throw Object.assign(new Error("no files"), {
              code: "cowork.files_unconfigured",
            });
          set(job, { room: room.left });
          if (gone()) return await cancelKept(job);
          const upload = await open(job);
          job.upload = upload.id;
          if (gone()) return await cancelKept(job);
          await sendParts(job, upload);
          if (gone()) return await cancelKept(job);
        }
        set(job, { sent: job.size });
        try {
          const file = await finish(job);
          if (!file) return await cancelKept(job);
          await forget(job);
          set(job, { state: "done", file });
          return;
        } catch (e) {
          if (!whole || !unknown(e)) throw e;
          // It lapsed meanwhile: from the start.
          whole = false;
          job.upload = undefined;
          set(job, { state: "sending", sent: 0 });
        }
      }
    } catch (e) {
      if (gone()) await cancelKept(job);
      else set(job, { state: "failed", refusal: e as FileRefusal });
    }
  };

  const running = new Set<Job>();
  const pump = () => {
    for (const job of jobs) {
      if (job.state !== "waiting") continue;
      const among = [...running].filter((j) => j.folder === job.folder);
      if (among.length >= (job.folder ? FOLDER_AT_ONCE : 1)) continue;
      running.add(job);
      set(job, { state: "sending" });
      void send(job).finally(() => {
        running.delete(job);
        if (job.batch) settle(job.batch.of);
        pump();
      });
    }
  };

  return {
    list: () => shown,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    add(files) {
      const batches = new Map<string, Batch>();
      for (const { host, after, target, blob, who, folder = false } of files) {
        const to =
          "parent" in target
            ? `in/${target.parent}`
            : `of/${target.page}/${target.version}`;
        const keep =
          who &&
          `upload/${who.person}/${who.org}/${to}/${blob.name}/${blob.size}/${blob.lastModified}`;
        // The same file chosen again goes on with the line it has.
        const same =
          keep && jobs.find((j) => j.keep === keep && j.state !== "done");
        if (same) {
          if (same.state === "failed") this.retry(same.key);
          continue;
        }
        let batch: Job["batch"];
        if (folder) {
          let of = batches.get(host);
          if (!of) {
            of = {
              folder: host,
              made: [],
              stand: [],
              older: port.listChildren(host).catch(() => []),
              placed: new Set(),
              finishing: Promise.resolve(),
            };
            batches.set(host, of);
          }
          batch = { of, at: of.made.push(undefined) - 1 };
        }
        jobs.push({
          batch,
          key: `up${++count}`,
          host,
          after,
          target,
          blob,
          folder,
          keep,
          name: blob.name,
          size: blob.size,
          state: "waiting",
          sent: 0,
          abort: new AbortController(),
        });
      }
      notify();
      pump();
    },
    retry(key) {
      const job = jobs.find((j) => j.key === key);
      if (job?.state !== "failed") return;
      set(job, { state: "waiting", refusal: undefined });
      pump();
    },
    cancel(key) {
      const job = jobs.find((j) => j.key === key);
      const over = ["finishing", "cancelling", "done"];
      if (!job || over.includes(job.state)) return;
      const running = job.state === "sending";
      job.abort.abort();
      set(job, { state: "cancelling" });
      // What runs cancels for itself once its call ends.
      if (!running) void cancelKept(job);
    },
    drop(key) {
      const job = jobs.find((j) => j.key === key);
      if (job) remove(job);
    },
    placed(key, line) {
      const at = jobs.findIndex((j) => j.key === key);
      if (at < 0) return;
      const [job] = jobs.splice(at, 1);
      for (const later of jobs.slice(at))
        if (later.host === job.host && later.after === job.after)
          later.after = line;
      notify();
    },
  };
}

const stores = new WeakMap<FilePort, Uploads>();

// The uploads of a port, which go on while the person is on another
// page.
export function uploadsOf(port: FilePort): Uploads {
  let store = stores.get(port);
  if (!store) stores.set(port, (store = uploads(port)));
  return store;
}

const NONE: readonly Sending[] = [];

export function useUploads(port: FilePort | undefined): readonly Sending[] {
  const store = port && uploadsOf(port);
  const subscribe = useCallback(
    (listener: () => void) => store?.subscribe(listener) ?? (() => {}),
    [store],
  );
  const list = useCallback(() => store?.list() ?? NONE, [store]);
  return useSyncExternalStore(subscribe, list, list);
}
