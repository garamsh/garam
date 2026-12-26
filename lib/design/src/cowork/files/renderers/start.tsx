import { useEffect, useState } from "react";

import { useT } from "../../env/env";
import type { FileAbout, FilePort } from "../port";

export interface Start {
  text: string;
  // Set where the file holds more than was read.
  cut: boolean;
}

// The first `most` bytes of an address as text.
export async function readStart(
  address: string,
  size: number,
  most: number,
  signal?: AbortSignal,
): Promise<Start> {
  // A range of an empty file is refused.
  if (size === 0) return { text: "", cut: false };
  const answer = await fetch(address, {
    headers: { Range: `bytes=0-${Math.min(size, most) - 1}` },
    signal,
  });
  if (!answer.ok || !answer.body) throw new Error(`read ${answer.status}`);
  const reader = answer.body.getReader();
  const decoder = new TextDecoder();
  let text = "";
  let left = most;
  // An address that answers the whole file is still read this far only.
  while (left > 0) {
    const { done, value } = await reader.read();
    if (done) break;
    const part = value.subarray(0, left);
    left -= part.length;
    text += decoder.decode(part, { stream: true });
  }
  await reader.cancel();
  const cut = size > most;
  // A character cut in half at the end is left out.
  if (!cut) text += decoder.decode();
  return { text, cut };
}

export function useStart(
  port: FilePort,
  file: FileAbout,
  most: number,
  fail: () => void,
): Start | undefined {
  const [start, setStart] = useState<Start>();
  const { page, size } = file;
  useEffect(() => {
    const gone = new AbortController();
    port
      .readAddress(page)
      .then((address) => readStart(address, size, most, gone.signal))
      .then(
        (got) => {
          if (!gone.signal.aborted) setStart(got);
        },
        () => {
          if (!gone.signal.aborted) fail();
        },
      );
    return () => gone.abort();
  }, [port, page, size, most, fail]);
  return start;
}

export function Rest({ cut }: { cut: boolean }) {
  const { t } = useT();
  if (!cut) return null;
  return (
    <p className="pt-1 text-xs text-muted-foreground">{t("file.startOnly")}</p>
  );
}
