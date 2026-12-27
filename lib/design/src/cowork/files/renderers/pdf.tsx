import {
  getDocument,
  GlobalWorkerOptions,
  type PDFDocumentLoadingTask,
  type PDFDocumentProxy,
} from "pdfjs-dist/legacy/build/pdf.mjs";
import {
  useEffect,
  useRef,
  useState,
  type MouseEvent,
  type UIEvent,
} from "react";

import { cn } from "../../../lib/class-names";
import { useEnv } from "../../env/env";
import type { FileViewProps } from "../registry";

// The build that carries what an older web view lacks: the desktop draws
// with whatever WebKitGTK the machine has.
GlobalWorkerOptions.workerSrc = new URL(
  "pdfjs-dist/legacy/build/pdf.worker.min.mjs",
  import.meta.url,
).href;

// Served by the app itself, from the copy pdfjs-assets.mjs makes. That
// module reads the disk, so no screen imports it.
const assets = (dir: string) => `/pdfjs/${dir}/`;

// How a file is opened (ADR-0387 decision 7). The library is used without
// its viewer, so no script of a document runs and no form is made; it
// has no eval to turn off. Without WebAssembly a font or a function of
// the file's is interpreted and never compiled, and a picture is decoded
// in JavaScript, which needs no leave from a page's policy.
export const OPEN = {
  enableXfa: false,
  useWasm: false,
  // The standard fonts are the ones shipped, whatever the machine has.
  useSystemFonts: false,
  cMapUrl: assets("cmaps"),
  standardFontDataUrl: assets("standard_fonts"),
  wasmUrl: assets("wasm"),
  // A part is read as one of the upload's was sent.
  rangeChunkSize: 4 * 1024 * 1024,
  disableAutoFetch: true,
  disableStream: true,
};

const LINKS = /^(https?|mailto):/i;

interface Link {
  url: string;
  // In percent of the page.
  left: number;
  top: number;
  width: number;
  height: number;
}

// One page, drawn while it is in sight and let go when it is not.
function Sheet({
  doc,
  number,
  ratio,
  fail,
}: {
  doc: PDFDocumentProxy;
  number: number;
  // Of the first page, until this one is read.
  ratio: number;
  fail: () => void;
}) {
  const { t, openExternal } = useEnv();
  const box = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const [seen, setSeen] = useState(false);
  const [own, setOwn] = useState<number>();
  const [links, setLinks] = useState<Link[]>([]);

  useEffect(() => {
    const watch = new IntersectionObserver(
      (entries) => setSeen(entries.at(-1)!.isIntersecting),
      { rootMargin: "200px" },
    );
    watch.observe(box.current!);
    return () => watch.disconnect();
  }, []);

  useEffect(() => {
    if (!seen) return;
    let gone = false;
    let drawing: { cancel: () => void } | undefined;
    const draw = async () => {
      const page = await doc.getPage(number);
      if (gone) return;
      const one = page.getViewport({ scale: 1 });
      const wide = box.current!.clientWidth || one.width;
      const viewport = page.getViewport({
        scale: (wide / one.width) * (devicePixelRatio || 1),
      });
      const el = canvas.current!;
      el.width = viewport.width;
      el.height = viewport.height;
      setOwn(one.width / one.height);
      const task = page.render({ canvas: el, viewport });
      drawing = task;
      await task.promise;
      const annotations = await page.getAnnotations();
      if (gone) return;
      setLinks(
        annotations.flatMap((a) => {
          if (a.subtype !== "Link" || !LINKS.test(a.url ?? "")) return [];
          const [ax, ay, bx, by] = a.rect as number[];
          const [x1, y1] = one.convertToViewportPoint(ax, ay);
          const [x2, y2] = one.convertToViewportPoint(bx, by);
          return {
            url: a.url,
            left: (Math.min(x1, x2) / one.width) * 100,
            top: (Math.min(y1, y2) / one.height) * 100,
            width: (Math.abs(x2 - x1) / one.width) * 100,
            height: (Math.abs(y2 - y1) / one.height) * 100,
          };
        }),
      );
    };
    draw().catch(() => {
      // A drawing stopped here is no fault of the file's.
      if (!gone) fail();
    });
    return () => {
      gone = true;
      drawing?.cancel();
    };
  }, [doc, number, seen, fail]);

  const follow = (e: MouseEvent, url: string) => {
    if (!openExternal) return;
    e.preventDefault();
    openExternal(url);
  };
  return (
    <div
      ref={box}
      className="relative w-full shrink-0"
      style={{ aspectRatio: own ?? ratio }}
    >
      {seen && (
        <>
          <canvas
            ref={canvas}
            role="img"
            aria-label={t("file.pdfPage", { n: number, count: doc.numPages })}
            className="size-full"
          />
          {links.map((link, i) => (
            <a
              key={i}
              data-touch-ok
              href={link.url}
              target="_blank"
              rel="noopener noreferrer"
              aria-label={link.url}
              onClick={(e) => follow(e, link.url)}
              className="absolute"
              style={{
                left: `${link.left}%`,
                top: `${link.top}%`,
                width: `${link.width}%`,
                height: `${link.height}%`,
              }}
            />
          ))}
        </>
      )}
    </div>
  );
}

export function Pdf({ file, port, large, framed, at, fail }: FileViewProps) {
  const [opened, setOpened] = useState<{
    doc: PDFDocumentProxy;
    ratio: number;
  }>();
  const { page } = file;

  useEffect(() => {
    let gone = false;
    let task: PDFDocumentLoadingTask | undefined;
    const open = async () => {
      const url = await port.readAddress(page);
      if (gone) return;
      // One that asks for a password is refused here, and downloads.
      task = getDocument({ ...OPEN, url });
      const doc = await task.promise;
      const first = (await doc.getPage(1)).getViewport({ scale: 1 });
      if (!gone) setOpened({ doc, ratio: first.width / first.height });
    };
    open().catch(() => {
      if (!gone) fail();
    });
    return () => {
      gone = true;
      void task?.destroy();
    };
  }, [port, page, fail]);

  const count = opened?.doc.numPages;
  useEffect(() => {
    if (count) at?.(1, count);
  }, [count, at]);

  if (!opened) return null;
  // The page that crosses the middle of the box.
  const scrolled = (e: UIEvent<HTMLDivElement>) => {
    const box = e.currentTarget;
    const middle = box.scrollTop + box.clientHeight / 2;
    const sheets = [...box.children] as HTMLElement[];
    const i = sheets.findIndex(
      (s) => s.offsetTop + s.offsetHeight - box.offsetTop > middle,
    );
    at?.((i < 0 ? sheets.length - 1 : i) + 1, opened.doc.numPages);
  };
  return (
    <div
      tabIndex={0}
      role="region"
      aria-label={file.name}
      onScroll={at && scrolled}
      className={cn(
        "flex flex-col gap-2 overflow-auto",
        framed
          ? "h-full items-center bg-muted px-3 pt-5 [&>*]:max-w-72.5"
          : "rounded-md border border-border",
        !framed && (large ? "max-h-[70vh]" : "max-h-80"),
      )}
    >
      {Array.from({ length: opened.doc.numPages }, (_, i) => (
        <Sheet
          key={i}
          doc={opened.doc}
          number={i + 1}
          ratio={opened.ratio}
          fail={fail}
        />
      ))}
    </div>
  );
}
