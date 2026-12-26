import type { Page } from "../port/model";

// What the filter of a folder sorts its cards into, in the order the
// chips stand.
export const KINDS = ["page", "folder", "document", "photo", "web"] as const;

export type Kind = (typeof KINDS)[number];

const PHOTOS = ["image/png", "image/jpeg", "image/gif", "image/webp"];
const WEBS = ["text/html", "image/svg+xml"];
const SHEETS =
  /^text\/csv$|spreadsheet|ms-excel|vnd\.oasis\.opendocument\.spreadsheet/;

export function kindOf(page: Page): Kind {
  if (!page.file) return page.folder ? "folder" : "page";
  if (PHOTOS.includes(page.file.type)) return "photo";
  return WEBS.includes(page.file.type) ? "web" : "document";
}

// The words that say what a card is, beside its count of pages.
export function saidKind(page: Page) {
  const type = page.file?.type ?? "";
  if (type === "application/pdf") return "pdf" as const;
  return SHEETS.test(type) ? ("sheet" as const) : kindOf(page);
}
