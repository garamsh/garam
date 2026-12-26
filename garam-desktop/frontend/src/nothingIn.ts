import type { Port } from "./coworkPort";

// Whether nothing at all is in a page, so that moving it to the trash
// loses nothing: no title, line, page or file inside, comment, grant,
// value or property of its own, and it is no template. One that cannot
// be read is not empty.
export async function nothingIn(port: Port, id: string): Promise<boolean> {
  try {
    const page = await port.getPage(id);
    const stored = port.stored(id);
    const written = page.blocks.some(
      (b) => b.type !== "hidden" && (b.type !== "p" || b.text !== ""),
    );
    if (
      written ||
      page.title.trim() ||
      stored?.kind !== "page" ||
      stored.sheet?.template ||
      stored.sheet?.asTemplate ||
      page.folder ||
      page.share?.length ||
      Object.keys(page.values).length ||
      page.sheet.length ||
      page.own?.length
    )
      return false;
    const found = await Promise.all([
      port.listPages(id),
      port.listPages(id, { trashed: true }),
      port.listShares(id),
    ]);
    if (found.some((list) => list.length)) return false;
    for (const resolved of [false, true]) {
      const said = await port.listComments?.(id, { resolved });
      if (said?.comments.length || said?.threads.length) return false;
    }
    return true;
  } catch {
    return false;
  }
}
