import { Undo2Icon } from "lucide-react";
import { type PointerEvent, useRef, useState } from "react";

import { useT } from "../env/env";

// The canvas's own size: strokes are kept in these units, so a canvas
// draws the same at any width.
const W = 640;
const H = 240;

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
