import type { Word } from "../messages.en";
import type { FileContent, FileUpload } from "../core/shop";

type Translate = (
  word: Word,
  values?: Record<string, string | number>,
) => string;

// What the person chose, as the core takes it: the name and the bytes
// in base64, as Wails carries a byte slice.
export async function readUpload(file: File): Promise<FileUpload> {
  const bytes = new Uint8Array(await file.arrayBuffer());
  let binary = "";
  const step = 0x8000;
  for (let at = 0; at < bytes.length; at += step)
    binary += String.fromCharCode(...bytes.subarray(at, at + step));
  return { name: file.name, data: btoa(binary) };
}

// Hands a file read to the person as a download.
export function saveContent(name: string, content: FileContent) {
  const raw = atob(content.data ?? "");
  const bytes = Uint8Array.from(raw, (c) => c.charCodeAt(0));
  const url = URL.createObjectURL(
    new Blob([bytes], { type: "application/octet-stream" }),
  );
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  URL.revokeObjectURL(url);
}

// A size in bytes, as a person reads it, in the words of their language.
export function sizeText(t: Translate, size: number) {
  if (size < 1024) return t("shop.size.bytes", { n: size });
  if (size < 1024 * 1024) {
    return t("shop.size.kib", { n: (size / 1024).toFixed(1) });
  }
  return t("shop.size.mib", { n: (size / (1024 * 1024)).toFixed(1) });
}

// The kinds the Store files a product under, as the platform names them.
export const STORE_KINDS = ["code", "docs", "design", "ops", "other"] as const;

// The most a person may attach to one order (ADR-0275).
export const MAX_ATTACHMENTS = 10;
