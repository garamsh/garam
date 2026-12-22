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
// The files sent at once into a drawer (ADR-0388 decision 6); into a
// body they go one by one, so their lines stand in the order chosen.
const DRAWER_AT_ONCE = 3;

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
  // A file of a drawer: no line of its words names it.
  drawer: boolean;
}

interface Job extends Sending {
  blob: File;
  // Where the upload's ID is kept, to go on after a reload.
  keep?: string;
  upload?: string;
  abort: AbortController;
  // The files sent into a drawer with this one, and its place among
  // them.
  batch?: { of: Batch; at: number };
}

export interface SendingFile {
  host: string;
  after: string | null;
  target: UploadTarget;
  blob: File;
  drawer?: boolean;
  // Names the signed-in person and organization; without it an upload
  // does not survive a reload.
  who?: { person: string; org: string };
}

// The files let go on a drawer together: the pages they made, by the
// order they were chosen in, and those pages in the order the server
// holds them.
interface Batch {
  drawer: string;
  made: (string | undefined)[];
  stand: string[];
}

// The moves that put the pages made into the order they were chosen in,
// each to stand right after the one chosen before it. `stand` is the
// order they are in, and is left as the moves put them.
export function reorder(
  chosen: string[],
  stand: string[],
): { page: string; after: string }[] {
  const moves: { page: string; after: string }[] = [];
  for (let i = 1; i < chosen.length; i++) {
    const [before, page] = [chosen[i - 1], chosen[i]];
    if (stand.indexOf(page) > stand.indexOf(before)) continue;
    moves.push({ page, after: before });
    stand.splice(stand.indexOf(page), 1);
    stand.splice(stand.indexOf(before) + 1, 0, page);
  }
  return moves;
}

// A file that is neither made nor waiting for a person.
const MOVING: SendingState[] = [
  "waiting",
  "sending",
  "finishing",
  "cancelling",
];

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
  // One drawer's order is mended at a time: a move is over before the
  // next is asked for.
  let mending = Promise.resolve();

  const notify = () => {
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
  // drawer may be closed (ADR-0388 decision 6).
  const settle = (batch: Batch) => {
    mending = mending.then(async () => {
      const of = jobs.filter((j) => j.batch?.of === batch);
      if (of.some((j) => MOVING.includes(j.state))) return;
      const chosen = batch.made.filter((page) => page !== undefined);
      for (const move of reorder(chosen, batch.stand))
        // A move refused leaves that page where it was made.
        await port
          .movePage(move.page, batch.drawer, move.after)
          .catch(() => {});
      for (const job of of) if (job.state === "done") remove(job);
    });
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
          await port.putPart(id, n, bytes, job.abort.signal);
          set(job, { sent: job.sent + bytes.size });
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
        set(job, { state: "finishing", sent: job.size });
        try {
          const file = await port.finishUpload(job.upload!);
          await forget(job);
          if (job.batch) {
            job.batch.of.made[job.batch.at] = file.page;
            job.batch.of.stand.push(file.page);
          }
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
      const among = [...running].filter((j) => j.drawer === job.drawer);
      if (among.length >= (job.drawer ? DRAWER_AT_ONCE : 1)) continue;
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
      for (const { host, after, target, blob, who, drawer = false } of files) {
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
        if (drawer) {
          let of = batches.get(host);
          if (!of)
            batches.set(host, (of = { drawer: host, made: [], stand: [] }));
          batch = { of, at: of.made.push(undefined) - 1 };
        }
        jobs.push({
          batch,
          key: `up${++count}`,
          host,
          after,
          target,
          blob,
          drawer,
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
