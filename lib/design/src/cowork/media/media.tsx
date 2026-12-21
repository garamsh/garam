import { FileIcon, Undo2Icon } from "lucide-react";
import { type PointerEvent, useRef, useState } from "react";

import { block } from "../editor/blocks";
import { useT } from "../env/env";
import type { Block } from "../port/model";

// The canvas's own size: strokes are kept in these units, so a canvas
// draws the same at any width.
const W = 640;
const H = 240;

// A picture small enough is kept with its line; a larger file keeps its
// name and size, as the platform keeps the bytes in the file node.
const KEEP_PICTURE = 400 * 1024;

// The line a dropped file becomes, written by `by`.
export async function fileBlock(file: File, by: string): Promise<Block> {
  const data =
    file.type.startsWith("image/") && file.size <= KEEP_PICTURE
      ? await new Promise<string | undefined>((done) => {
          const reader = new FileReader();
          reader.onload = () => done(String(reader.result));
          reader.onerror = () => done(undefined);
          reader.readAsDataURL(file);
        })
      : undefined;
  return block("file", by, undefined, {
    file: { name: file.name, size: file.size, type: file.type, data },
  });
}

const size = (bytes: number) =>
  bytes < 1024
    ? `${bytes} B`
    : bytes < 1024 * 1024
      ? `${Math.round(bytes / 1024)} KB`
      : `${(bytes / 1024 / 1024).toFixed(1)} MB`;

export function FileLine({ file }: { file: NonNullable<Block["file"]> }) {
  if (file.data)
    return (
      <figure className="py-1">
        {/* eslint-disable-next-line @next/next/no-img-element -- a picture kept with its line as a data URL, which next/image does not serve */}
        <img
          src={file.data}
          alt={file.name}
          className="max-h-80 max-w-full rounded-md"
        />
        <figcaption className="mt-1 text-xs text-muted-foreground">
          {file.name} · {size(file.size)}
        </figcaption>
      </figure>
    );
  return (
    <div className="flex h-10 items-center gap-2 rounded-md px-1 text-page">
      <FileIcon className="size-4 shrink-0 text-muted-foreground" />
      <span className="truncate">{file.name}</span>
      <span className="shrink-0 text-sm text-muted-foreground">
        {size(file.size)}
      </span>
    </div>
  );
}

// A canvas drawn on with a pointer, a pen or a finger. Each stroke is
// one change, so Ctrl+Z and the versions take it back like a word.
export function Canvas({
  strokes,
  readOnly,
  set,
}: {
  strokes: string[];
  readOnly: boolean;
  set: (strokes: string[]) => void;
}) {
  const { t } = useT();
  const svg = useRef<SVGSVGElement>(null);
  const [drawing, setDrawing] = useState<string | null>(null);

  const point = (e: PointerEvent) => {
    const box = svg.current!.getBoundingClientRect();
    const x = ((e.clientX - box.left) / box.width) * W;
    const y = ((e.clientY - box.top) / box.height) * H;
    return `${x.toFixed(1)} ${y.toFixed(1)}`;
  };
  const down = (e: PointerEvent<SVGSVGElement>) => {
    if (readOnly || e.button !== 0) return;
    // Keeps the stroke going when the pointer leaves the canvas; a
    // pointer the browser no longer tracks draws without it.
    try {
      e.currentTarget.setPointerCapture(e.pointerId);
    } catch {
      /* drawn without capture */
    }
    setDrawing(`M${point(e)}`);
  };
  const move = (e: PointerEvent) => {
    if (drawing) setDrawing(`${drawing} L${point(e)}`);
  };
  const up = () => {
    if (!drawing) return;
    set([...strokes, drawing.includes("L") ? drawing : `${drawing} l0.1 0`]);
    setDrawing(null);
  };

  return (
    <div className="group/canvas relative my-1">
      <svg
        ref={svg}
        role="img"
        aria-label={t("block.canvas")}
        viewBox={`0 0 ${W} ${H}`}
        onPointerDown={down}
        onPointerMove={move}
        onPointerUp={up}
        onPointerCancel={up}
        className="aspect-[8/3] w-full touch-none rounded-lg bg-muted/50 text-foreground"
        style={{ cursor: readOnly ? "default" : "crosshair" }}
      >
        {[...strokes, ...(drawing ? [drawing] : [])].map((d, i) => (
          <path
            key={i}
            d={d}
            fill="none"
            stroke="currentColor"
            strokeWidth={2.5}
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        ))}
      </svg>
      {strokes.length === 0 && !drawing && (
        <p className="pointer-events-none absolute inset-0 flex items-center justify-center text-sm text-muted-foreground">
          {readOnly ? t("canvas.empty") : t("canvas.hint")}
        </p>
      )}
      {!readOnly && strokes.length > 0 && (
        <button
          type="button"
          onClick={() => set(strokes.slice(0, -1))}
          aria-label={t("canvas.undo")}
          title={t("canvas.undo")}
          className="absolute top-1 right-1 flex size-8 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground touch:size-11"
        >
          <Undo2Icon className="size-4" />
        </button>
      )}
    </div>
  );
}
