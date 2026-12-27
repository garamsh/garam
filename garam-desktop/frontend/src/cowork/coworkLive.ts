import type { Page } from "@garam/design/cowork/port/model";

import type { CoworkSpace, StoredPage } from "../core/coworkCore";
import { answeredInTime } from "../core/tasks";
import type { Port } from "./coworkPort";
import { gone } from "./coworkRefusal";

// How often an organization's open page is asked for new comments.
export const COMMENTS_POLL = 15_000;

// Follows a page while it is open: what its live document tells of, and
// the comments of an organization's, which it does not.
export function openLive(
  cowork: CoworkSpace,
  {
    given,
    getPage,
    fetched,
  }: {
    // The revision of the comments each page was last given out with.
    given: ReadonlyMap<string, number | undefined>;
    getPage: (id: string) => Promise<Page>;
    fetched: (id: string, asked: Promise<StoredPage>) => Promise<Page>;
  },
): NonNullable<Port["openLive"]> {
  return (id, onChange, onLost, onCursors) => {
    const lost = (e: Error) => {
      // A read that only failed is read again at the next change.
      if (gone(e)) onLost?.(e);
    };
    // What the screen was last told, which a list read in between does
    // not move.
    let told = given.get(id);
    const tell = (page: Page) => {
      told = page.commentsState?.revision;
      onChange(page);
    };
    const stop = cowork.pages.watch(
      id,
      () => {
        getPage(id).then(tell, lost);
      },
      onCursors,
    );
    // The live document of an organization's page does not tell of a
    // comment, which moves the page's revision and nothing else. The
    // next read is asked once the one before it is over.
    let timer: ReturnType<typeof setTimeout> | undefined;
    let closed = false;
    const poll = () => {
      timer = setTimeout(() => {
        fetched(id, answeredInTime(cowork.pages.get(id)))
          .then(
            (page) => {
              if (!closed && page.commentsState?.revision !== told) tell(page);
            },
            (e: Error) => {
              if (!closed) lost(e);
            },
          )
          .finally(() => {
            if (!closed) poll();
          });
      }, COMMENTS_POLL);
    };
    if (cowork.storage === "server") poll();
    return {
      close: () => {
        closed = true;
        clearTimeout(timer);
        stop();
      },
      place: stop.place,
    };
  };
}
