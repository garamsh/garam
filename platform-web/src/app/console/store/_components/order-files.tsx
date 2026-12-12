import { Paperclip } from "lucide-react";

import type { OrderFile } from "@/features/orgs";
import { readLocale } from "@/lib/locale-server";
import { translator } from "@/lib/messages";

/** A size as people read it: bytes below a KiB, then KiB or MiB. */
export function sizeText(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KiB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MiB`;
}

/**
 * The files of an order, each a download. `base` is the path whose
 * `/{file}` serves one, which sits behind the session.
 */
export async function OrderFiles({
  base,
  files,
}: {
  base: string;
  files: readonly OrderFile[];
}) {
  const t = translator(await readLocale());
  return (
    <ul className="flex flex-col gap-1">
      {files.map((file) => (
        <li key={file.id}>
          <a
            href={`${base}/${encodeURIComponent(file.id)}`}
            download
            aria-label={t("store.order.download", { name: file.name })}
            className="inline-flex items-center gap-2 underline-offset-4 hover:underline"
          >
            <Paperclip aria-hidden className="size-4" />
            <span className="wrap-anywhere">{file.name}</span>
            <span className="text-muted-foreground">{sizeText(file.size)}</span>
          </a>
        </li>
      ))}
    </ul>
  );
}
