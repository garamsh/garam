import "@excalidraw/excalidraw/index.css";

import type {
  BinaryFiles,
  ExcalidrawImperativeAPI,
} from "@excalidraw/excalidraw/types";
import type { ExcalidrawElement } from "@excalidraw/excalidraw/element/types";
import { Button } from "@garam/design/ui/button";
import { Download, Plus } from "lucide-react";
import { lazy, Suspense, useEffect, useRef, useState } from "react";

import {
  type CanvasPage,
  canvasProblem,
  MAX_CANVAS_PAGES,
  newPage,
} from "./canvasDocument";
import { type CanvasImages, ImageRefused } from "./canvasImages";
import { useLanguage, useT } from "../i18n";
import { message } from "../lib/message";

// Excalidraw is large and only a canvas needs it, so it is read when
// the first canvas opens. Its fonts are served from the app itself.
const Excalidraw = lazy(async () => {
  (window as { EXCALIDRAW_ASSET_PATH?: string }).EXCALIDRAW_ASSET_PATH =
    "/excalidraw/";
  const { Excalidraw } = await import("@excalidraw/excalidraw");
  return { default: Excalidraw };
});

const darkNow = () => document.documentElement.classList.contains("dark");

// What a set of elements is, by id and version: Excalidraw raises an
// element's version with every change to it.
const signature = (elements: readonly ExcalidrawElement[]) =>
  elements.map((e) => `${e.id}:${e.version}`).join(",");

// The pages of a canvas, one board each, drawn with Excalidraw. The
// pages are the caller's: what is drawn is handed to change, and the
// board shows the pages as they come back, so what other editors draw
// appears. Without change the canvas is only looked at.
export function CanvasEditor({
  pages,
  change,
  images,
}: {
  pages: readonly CanvasPage[];
  change?: (pages: CanvasPage[]) => void;
  // The hub's images of the canvas: shown on the board, and where there
  // is change, put when one is added.
  images?: CanvasImages;
}) {
  const t = useT();

  // What a failed read or put of images, or of the document, says in the
  // person's language.
  const refusal = (err: unknown) =>
    err instanceof ImageRefused ? t(err.word, err.values) : message(err, t);
  const { spoken } = useLanguage();
  const [current, setCurrent] = useState(pages[0].id);
  const [dark, setDark] = useState(darkNow);
  const [api, setApi] = useState<ExcalidrawImperativeAPI | null>(null);
  const [problem, setProblem] = useState<string>();
  // Counted up to show the page as it is kept after a change the hub
  // would refuse was drawn.
  const [reverted, setReverted] = useState(0);
  const latest = useRef(pages);
  latest.current = pages;
  // The elements the board and the pages last agreed on. Excalidraw
  // rewrites an element it restores, so the board is set to the pages
  // only where they moved from what it last had.
  const known = useRef("");
  // The ids of the images the hub holds, and the sends waiting for an
  // image to be put, so the element that names an image is written
  // after it.
  const held = useRef(new Set<string>());
  const queue = useRef<Promise<void>>(Promise.resolve());
  const waiting = useRef(0);

  useEffect(() => {
    const watch = new MutationObserver(() => setDark(darkNow()));
    watch.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["class"],
    });
    return () => watch.disconnect();
  }, []);

  const found = pages.find((p) => p.id === current) ?? pages[0];
  // An element deleted by another editor is not drawn.
  const page = {
    ...found,
    elements: found.elements.filter((e) => !e.isDeleted),
  };

  // The board follows the pages: an element another editor changed, or
  // one drawn here that was not kept, is set to what the page holds.
  const shown = signature(page.elements);
  useEffect(() => {
    if (!api || shown === known.current) return;
    known.current = shown;
    api.updateScene({ elements: page.elements });
  }, [api, shown, reverted]);

  // The images the hub keeps are given to the board when it opens, and
  // again when the page names one the hub held no image of then: one
  // another editor put.
  const wanted = page.elements
    .flatMap((e) => ("fileId" in e && e.fileId ? [e.fileId] : []))
    .filter((id) => !held.current.has(id))
    .join(",");
  const opened = useRef<unknown>(null);
  useEffect(() => {
    if (!api || !images) return;
    if (opened.current === api && wanted === "") return;
    opened.current = api;
    let current = true;
    images.list().then(
      (files) => {
        if (!current) return;
        files.forEach((f) => held.current.add(f.id));
        if (files.length > 0) api.addFiles(files);
      },
      (err) => current && setProblem(refusal(err)),
    );
    return () => {
      current = false;
    };
  }, [api, images, wanted]);

  const revert = () => {
    known.current = "";
    setReverted((n) => n + 1);
  };

  const send = (next: CanvasPage[]) => {
    const refused = canvasProblem(next);
    setProblem(refused && t(refused.word, refused.values));
    if (refused) return revert();
    change?.(next);
  };

  // Puts the images the elements name that the hub does not hold, then
  // sends the pages. A send that comes while another waits goes after it.
  const sendWith = (next: CanvasPage[], files: BinaryFiles) => {
    const fresh = next
      .flatMap((p) => p.elements)
      .flatMap((e) => ("fileId" in e && e.fileId ? [e.fileId] : []))
      .filter((id) => files[id] && !held.current.has(id));
    if (fresh.length === 0 && waiting.current === 0) return send(next);
    waiting.current++;
    queue.current = queue.current
      .then(async () => {
        for (const id of fresh) {
          if (held.current.has(id)) continue;
          await images?.put(files[id]);
          held.current.add(id);
        }
        send(next);
      })
      .catch((err) => {
        setProblem(refusal(err));
        revert();
      })
      .finally(() => {
        waiting.current--;
      });
  };

  const draw = (
    elements: readonly ExcalidrawElement[],
    state?: { newElement?: unknown; multiElement?: unknown },
    files: BinaryFiles = {},
  ) => {
    // Excalidraw reports with every move of the pen. A stroke or a line
    // still being drawn is judged once it is done, so the board is not
    // set back under the pen.
    if (state?.newElement || state?.multiElement) return;
    const kept = elements.filter((e) => !e.isDeleted);
    const reported = signature(kept);
    if (reported === known.current) return;
    known.current = reported;
    sendWith(
      latest.current.map((p) =>
        p.id === page.id ? { ...p, elements: kept } : p,
      ),
      files,
    );
  };

  // The page as it is drawn, as a PNG the person saves.
  const exportPng = async () => {
    if (!api) return;
    try {
      const { exportToBlob } = await import("@excalidraw/excalidraw");
      const blob = await exportToBlob({
        elements: page.elements,
        files: api.getFiles(),
        mimeType: "image/png",
        appState: { exportBackground: true, exportWithDarkMode: dark },
        exportPadding: 20,
      });
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = `${found.name.replace(/[\\/:*?"<>|]/g, "_") || t("canvas.page")}.png`;
      link.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      setProblem(refusal(err));
    }
  };

  const add = () => {
    const added = newPage(`Page ${pages.length + 1}`);
    send([...pages, added]);
    setCurrent(added.id);
  };

  return (
    <div className="flex flex-col gap-2">
      <div
        role="tablist"
        aria-label={t("canvas.pages")}
        className="flex items-center gap-1 overflow-x-auto"
      >
        {pages.map((p) => (
          <Button
            key={p.id}
            type="button"
            role="tab"
            aria-selected={p.id === page.id}
            variant={p.id === page.id ? "secondary" : "ghost"}
            size="sm"
            onClick={() => setCurrent(p.id)}
          >
            {p.name}
          </Button>
        ))}
        {change && (
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label={t("canvas.addPage")}
            disabled={pages.length >= MAX_CANVAS_PAGES}
            onClick={add}
          >
            <Plus />
          </Button>
        )}
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label={t("canvas.exportPng")}
          className="ml-auto"
          disabled={!api || page.elements.length === 0}
          onClick={() => void exportPng()}
        >
          <Download />
        </Button>
      </div>
      {problem && (
        <p role="alert" className="text-xs text-danger">
          {problem}
        </p>
      )}
      <div className="h-[32rem] overflow-hidden rounded-xl border">
        <Suspense fallback={null}>
          <Excalidraw
            key={page.id}
            excalidrawAPI={setApi}
            initialData={{ elements: page.elements, scrollToContent: true }}
            viewModeEnabled={!change}
            theme={dark ? "dark" : "light"}
            langCode={spoken === "ko" ? "ko-KR" : "en"}
            onChange={
              change
                ? (elements, state, files) => draw(elements, state, files)
                : undefined
            }
            UIOptions={{
              canvasActions: { loadScene: false, export: false },
              tools: { image: Boolean(change && images) },
            }}
          />
        </Suspense>
      </div>
    </div>
  );
}
