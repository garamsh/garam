import type { Block, Page } from "../port/model";

// The pages a page that is no drawer lists below its text: all but the
// files a line of its body names, which are in sight there already
// (ADR-0388 decision 4).
export function listed(children: Page[], blocks: Block[]): Page[] {
  const named = new Set(
    blocks.flatMap((b) => (b.type === "page" && b.ref ? [b.ref] : [])),
  );
  return children.filter((c) => !c.file || !named.has(c.id));
}
