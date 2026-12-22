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

// The files on their way into a drawer. `kept` is told when one is made,
// and again once their order is mended and their lines go.
export function useDrawerUploads(
  drawer: string | null,
  kept?: () => void,
): Sending[] {
  const { files: port } = useEnv();
  const sendings = useUploads(port).filter(
    (s) => s.drawer && s.host === drawer,
  );
  const made = sendings.filter((s) => s.state === "done").length;

  const told = useRef(0);
  useEffect(() => {
    if (made !== told.current) kept?.();
    told.current = made;
  }, [made, kept]);

  return sendings;
}
