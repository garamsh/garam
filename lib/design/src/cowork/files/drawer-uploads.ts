import { useEffect, useRef } from "react";

import { useEnv } from "../env/env";
import type { CoworkEnv } from "../env/env";
import { type Sending, uploadsOf, useUploads } from "./upload";

// What was let go on a drawer: the files, and whether a folder, which
// is not taken (ADR-0388 decision 6), was among them.
export function droppedFiles(data: DataTransfer): {
  files: File[];
  folder: boolean;
} {
  const items = [...(data.items ?? [])].filter((i) => i.kind === "file");
  if (!items.length) return { files: [...data.files], folder: false };
  const files: File[] = [];
  let folder = false;
  for (const item of items) {
    if (item.webkitGetAsEntry?.()?.isDirectory) folder = true;
    else {
      const file = item.getAsFile();
      if (file) files.push(file);
    }
  }
  return { files, folder };
}

// Sends files into a drawer as its last pages, in the order given.
export function sendToDrawer(
  env: Pick<CoworkEnv, "files" | "signedIn">,
  drawer: string,
  files: File[],
) {
  if (!env.files) return;
  uploadsOf(env.files).add(
    files.map((blob) => ({
      host: drawer,
      after: null,
      target: { parent: drawer },
      blob,
      drawer: true,
      who: env.signedIn,
    })),
  );
}

// The moves that put the files made into the order they were chosen in,
// where one made sooner was chosen later: each to stand before the one
// chosen after it. `chosen` is in the order chosen.
export function reorder(
  chosen: { page: string; kept: number }[],
): { page: string; before: string }[] {
  const moves: { page: string; before: string }[] = [];
  // Where each stands among those made, the last one never moved.
  const at = new Map(chosen.map((c) => [c.page, c.kept]));
  for (let i = chosen.length - 2; i >= 0; i--) {
    const [one, next] = [chosen[i], chosen[i + 1]];
    if (at.get(one.page)! < at.get(next.page)!) continue;
    moves.push({ page: one.page, before: next.page });
    at.set(one.page, at.get(next.page)! - 1 / (chosen.length + 1));
  }
  return moves;
}

// The files on their way into a drawer. Each one made is told to
// `kept`; once none is on its way, `movePage` mends the order and the
// lines of those made go.
export function useDrawerUploads(
  drawer: string | null,
  actions: {
    kept?: () => void;
    movePage: (id: string, before: string) => void;
  },
): Sending[] {
  const { files: port } = useEnv();
  const sendings = useUploads(port).filter(
    (s) => s.drawer && s.host === drawer,
  );
  const done = sendings.filter((s) => s.state === "done" && s.file);
  const moving = sendings.some(
    (s) => !["done", "failed", "cancelFailed"].includes(s.state),
  );
  const made = done.length;
  const { kept, movePage } = actions;

  const told = useRef(0);
  useEffect(() => {
    if (made > told.current) kept?.();
    told.current = made;
  }, [made, kept]);

  useEffect(() => {
    if (!port || moving || !done.length) return;
    const chosen = done.map((s) => ({ page: s.file!.page, kept: s.kept! }));
    for (const move of reorder(chosen)) movePage(move.page, move.before);
    for (const s of done) uploadsOf(port).drop(s.key);
  }, [port, moving, done, movePage]);

  return sendings;
}
