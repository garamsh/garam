import type { Page } from "../port/model";
import { pageTitle } from "../tree/title";
import { plain } from "../editor/blocks";
import type { Pages } from "../tree/tree";

// The pages a query finds: those whose title starts with it first, then
// those whose title holds it, then those whose body does; the newest
// first among equals. With no query, the seven touched last.
export function findPages(
  pages: Pages,
  query: string,
  t: (word: "skills" | "untitled") => string,
  allow: (page: Page) => boolean = () => true,
): Page[] {
  const q = query.trim().toLowerCase();
  const all = Object.values(pages).filter((p) => !p.trashed && allow(p));
  if (!q) return [...all].sort((a, b) => b.at - a.at).slice(0, 7);
  const scored = all
    .map((p) => {
      const title = pageTitle(p, t).toLowerCase();
      const body = p.blocks
        .map((b) => plain(b.text))
        .join(" ")
        .toLowerCase();
      const score = title.startsWith(q)
        ? 0
        : title.includes(q)
          ? 1
          : body.includes(q)
            ? 2
            : -1;
      return { p, score };
    })
    .filter((x) => x.score >= 0)
    .sort((a, b) => a.score - b.score || b.p.at - a.p.at);
  return scored.slice(0, 8).map((x) => x.p);
}

// The trashed pages a query lists: typing the trash's name lists every
// page in it; any other words list the trashed pages they match.
export function findTrashed(
  pages: Pages,
  query: string,
  trashWord: string,
): { pages: Page[]; all: boolean } {
  const q = query.trim().toLowerCase();
  const all = q !== "" && trashWord.toLowerCase().startsWith(q);
  return {
    all,
    pages: q
      ? Object.values(pages).filter(
          (p) => p.trashed && (all || p.title.toLowerCase().includes(q)),
        )
      : [],
  };
}

// A page's place: the titles above it, joined.
export function pathOf(
  pages: Pages,
  p: Page,
  t: (word: "skills" | "untitled") => string,
): string {
  const names: string[] = [];
  let at = p.parent ? pages[p.parent] : undefined;
  while (at) {
    names.unshift(pageTitle(at, t));
    at = at.parent ? pages[at.parent] : undefined;
  }
  return names.join(" / ");
}
