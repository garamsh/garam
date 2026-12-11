import { useEffect, useRef, useState } from "react";
import type * as Y from "yjs";

import { CanvasEditor } from "./CanvasEditor";
import {
  type CanvasPage,
  canvasOf,
  emptyCanvas,
  encodeCanvas,
} from "./canvasDocument";
import { changesBetween } from "./textSync";

// The origin of what this editor writes, so the observer tells it from
// what the hub and other editors send.
const LOCAL = Symbol("canvas");

// A canvas edited live: the pages are the document's text, so what
// another editor, person or bot, draws appears here and what is drawn
// here is sent as the lines it changes.
export function CanvasLive({ text }: { text: Y.Text }) {
  const [pages, setPages] = useState<CanvasPage[]>(
    () => canvasOf(text.toString()) ?? emptyCanvas(),
  );
  const latest = useRef(pages);
  latest.current = pages;

  useEffect(() => {
    const seen = (_: unknown, tr: Y.Transaction) => {
      if (tr.origin === LOCAL) return;
      // Text that does not read as a canvas is left as the board shows.
      const read = canvasOf(text.toString());
      if (read) setPages(read);
    };
    text.observe(seen);
    return () => text.unobserve(seen);
  }, [text]);

  const write = (next: CanvasPage[]) => {
    const now = text.toString();
    const written = encodeCanvas(next);
    // From the last change to the first, so each span is still where
    // the text it was found in has it.
    text.doc?.transact(() => {
      for (const c of changesBetween(now, written).reverse()) {
        text.delete(c.start, c.end - c.start);
        text.insert(c.start, c.inserted);
      }
    }, LOCAL);
    setPages(next);
  };

  return <CanvasEditor pages={pages} change={write} />;
}
