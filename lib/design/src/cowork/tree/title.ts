import type { Page } from "../port/model";

// What a screen calls a page: the skills' page by the screen's word,
// whatever its title, and a page with none by the word for that.
export function pageTitle(
  page: Pick<Page, "title" | "reserved"> | null | undefined,
  t: (word: "skills" | "untitled") => string,
): string {
  if (page?.reserved) return t("skills");
  return page?.title || t("untitled");
}
