import { useEffect, useState } from "react";
import type * as Y from "yjs";

import { CanvasEditor } from "./CanvasEditor";
import { CanvasUnreadable } from "./CanvasUnreadable";
import { type CanvasPage, canvasOf, encodeCanvas } from "./canvasDocument";
import type { CanvasImages } from "./canvasImages";
import { changesBetween } from "./textSync";

// The origin of what this editor writes, so the observer tells it from
// what the hub and other editors send.
const LOCAL = Symbol("canvas");

// A canvas edited live: the pages are the document's text, so what
// another editor, person or bot, draws appears here and what is drawn
// here is sent as the lines it changes.
export function CanvasLive({
  text,
  images,
}: {
  text: Y.Text;
  images?: CanvasImages;
}) {
  // Undefined where the text does not read as a canvas: it is then shown
  // as it is and nothing is written over it.
  const [pages, setPages] = useState<CanvasPage[] | undefined>(() =>
    canvasOf(text.toString()),
  );

  useEffect(() => {
    const seen = (_: unknown, tr: Y.Transaction) => {
      if (tr.origin === LOCAL) return;
      setPages(canvasOf(text.toString()));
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

  if (!pages) return <CanvasUnreadable content={text.toString()} />;
  return <CanvasEditor pages={pages} change={write} images={images} />;
}
