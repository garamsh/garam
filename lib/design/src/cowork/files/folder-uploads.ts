import { useEffect, useRef } from "react";

import { useEnv } from "../env/env";
import type { CoworkEnv } from "../env/env";
import { type Sending, uploadsOf, useUploads } from "./upload";

// What was let go on a folder: the files, and whether a directory, which
// is not taken (ADR-0388 decision 6), was among them.
export function droppedFiles(data: DataTransfer): {
  files: File[];
  directory: boolean;
} {
  const items = [...(data.items ?? [])].filter((i) => i.kind === "file");
  if (!items.length) return { files: [...data.files], directory: false };
  const files: File[] = [];
  let directory = false;
  for (const item of items) {
    if (item.webkitGetAsEntry?.()?.isDirectory) directory = true;
    else {
      const file = item.getAsFile();
      if (file) files.push(file);
    }
  }
  return { files, directory };
}

// Sends files into a folder as its last pages, in the order given.
export function sendToFolder(
  env: Pick<CoworkEnv, "files" | "signedIn">,
  folder: string,
  files: File[],
) {
  if (!env.files) return;
  uploadsOf(env.files).add(
    files.map((blob) => ({
      host: folder,
      after: null,
      target: { parent: folder },
      blob,
      folder: true,
      who: env.signedIn,
    })),
  );
}

// The files on their way into a folder. `kept` is told when one is made,
// and again once their order is mended and their lines go.
export function useFolderUploads(
  folder: string | null,
  kept?: () => void,
): Sending[] {
  const { files: port } = useEnv();
  const sendings = useUploads(port).filter(
    (s) => s.folder && s.host === folder,
  );
  const made = sendings.filter((s) => s.state === "done").length;

  const told = useRef(0);
  useEffect(() => {
    if (made !== told.current) kept?.();
    told.current = made;
  }, [made, kept]);

  return sendings;
}
