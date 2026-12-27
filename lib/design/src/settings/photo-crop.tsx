import { MinusIcon, PlusIcon, XIcon } from "lucide-react";
import { Slider } from "radix-ui";
import {
  type KeyboardEvent,
  type PointerEvent,
  useCallback,
  useRef,
  useState,
} from "react";

import { Button } from "../ui/button";
import { Dialog, DialogContent, DialogTitle } from "../ui/dialog";
import { useEnv } from "./env";
import {
  cut,
  drawn,
  type Frame,
  moved,
  type Size,
  WHOLE,
  ZOOM_MAX,
  zoomed,
} from "./photo-frame";

export type Picture = Size & { source: ImageBitmap; url: string };

// The side of the square that is sent, in pixels.
export const PHOTO_SIDE = 512;

// Draws what the frame holds. Only these pixels leave the browser: what
// the file said of where and when it was taken stays behind.
function square(picture: Picture, frame: Frame): Promise<Blob> {
  const canvas = document.createElement("canvas");
  canvas.width = PHOTO_SIDE;
  canvas.height = PHOTO_SIDE;
  const context = canvas.getContext("2d");
  if (!context) return Promise.reject(new Error("no canvas"));
  // A JPEG has no transparency, which would otherwise come out black.
  context.fillStyle = "#fff";
  context.fillRect(0, 0, PHOTO_SIDE, PHOTO_SIDE);
  const { left, top, side } = cut(picture, frame);
  context.drawImage(
    picture.source,
    left,
    top,
    side,
    side,
    0,
    0,
    PHOTO_SIDE,
    PHOTO_SIDE,
  );
  return new Promise((resolve, reject) =>
    canvas.toBlob(
      (blob) => (blob ? resolve(blob) : reject(new Error("no picture"))),
      "image/jpeg",
      0.9,
    ),
  );
}

const STEP = 0.2;
const NUDGE = 0.02;

// The window a picture is framed in before it is sent.
export function PhotoCrop({
  picture,
  save,
  pickAnother,
  close,
}: {
  picture: Picture;
  save: (square: Blob) => Promise<void>;
  pickAnother: () => void;
  close: () => void;
}) {
  const { t } = useEnv();
  const [frame, setFrame] = useState(WHOLE);
  const [saving, setSaving] = useState(false);
  const [failed, setFailed] = useState(false);
  const circle = useRef<HTMLDivElement>(null);
  // Where each pointer down on the picture was last.
  const pointers = useRef(new Map<number, { x: number; y: number }>());
  const zoomTo = useCallback(
    (next: (zoom: number) => number) =>
      setFrame((frame) => zoomed(picture, frame, next(frame.zoom))),
    [picture],
  );

  // React's own wheel listener cannot keep the page from scrolling.
  const stage = useCallback(
    (node: HTMLDivElement | null) => {
      if (!node) return;
      const wheel = (event: WheelEvent) => {
        event.preventDefault();
        zoomTo((zoom) => zoom * Math.exp(-event.deltaY / 500));
      };
      node.addEventListener("wheel", wheel, { passive: false });
      return () => node.removeEventListener("wheel", wheel);
    },
    [zoomTo],
  );

  function drag(event: PointerEvent) {
    const last = pointers.current.get(event.pointerId);
    const width = circle.current?.clientWidth;
    if (!last || !width) return;
    const now = { x: event.clientX, y: event.clientY };
    const other = [...pointers.current].find(
      ([id]) => id !== event.pointerId,
    )?.[1];
    pointers.current.set(event.pointerId, now);
    if (!other) {
      setFrame((frame) =>
        moved(
          picture,
          frame,
          (now.x - last.x) / width,
          (now.y - last.y) / width,
        ),
      );
      return;
    }
    // Two fingers size the picture by how far apart they move.
    const before = Math.hypot(last.x - other.x, last.y - other.y);
    const after = Math.hypot(now.x - other.x, now.y - other.y);
    if (before) zoomTo((zoom) => (zoom * after) / before);
  }

  function key(event: KeyboardEvent) {
    const nudge: Record<string, [number, number]> = {
      ArrowLeft: [-NUDGE, 0],
      ArrowRight: [NUDGE, 0],
      ArrowUp: [0, -NUDGE],
      ArrowDown: [0, NUDGE],
    };
    const by = nudge[event.key];
    if (by) setFrame((frame) => moved(picture, frame, ...by));
    else if (event.key === "+" || event.key === "=") zoomTo((z) => z + STEP);
    else if (event.key === "-") zoomTo((z) => z - STEP);
    else return;
    event.preventDefault();
  }

  async function send() {
    setSaving(true);
    setFailed(false);
    try {
      await save(await square(picture, frame));
      close();
    } catch {
      setFailed(true);
      setSaving(false);
    }
  }

  const size = drawn(picture, frame.zoom);
  const lift = (event: PointerEvent) =>
    pointers.current.delete(event.pointerId);
  return (
    <Dialog open onOpenChange={(open) => !open && !saving && close()}>
      <DialogContent
        showCloseButton={false}
        aria-describedby={undefined}
        overlayClassName="bg-black/45 dark:bg-black/60"
        // A phone draws it up from the bottom.
        className="gap-0 rounded-2xl px-6 pt-4.5 pb-5.5 max-sm:top-auto max-sm:bottom-0 max-sm:max-w-full max-sm:translate-y-0 max-sm:rounded-b-none max-sm:px-4 sm:max-w-md"
      >
        <div className="mb-3.5 flex items-center">
          <DialogTitle className="flex-1 text-lg leading-7 font-[650]">
            {t("prefs.photo")}
          </DialogTitle>
          <Button
            variant="ghost"
            size="icon-sm"
            className="-mr-1.5 max-sm:size-11"
            aria-label={t("prefs.cancel")}
            disabled={saving}
            onClick={close}
          >
            <XIcon />
          </Button>
        </div>
        <div
          ref={stage}
          role="application"
          aria-label={t("prefs.photoFrame")}
          tabIndex={0}
          className="relative aspect-square w-full cursor-grab touch-none overflow-hidden rounded-lg bg-black p-3.5 select-none"
          onKeyDown={key}
          onPointerDown={(event) => {
            event.currentTarget.setPointerCapture(event.pointerId);
            pointers.current.set(event.pointerId, {
              x: event.clientX,
              y: event.clientY,
            });
          }}
          onPointerMove={drag}
          onPointerUp={lift}
          onPointerCancel={lift}
        >
          <div ref={circle} className="relative size-full">
            <img
              alt=""
              draggable={false}
              src={picture.url}
              className="absolute max-w-none"
              style={{
                width: `${size.width * 100}%`,
                height: `${size.height * 100}%`,
                left: `${(0.5 + frame.x - size.width / 2) * 100}%`,
                top: `${(0.5 + frame.y - size.height / 2) * 100}%`,
              }}
            />
            <div className="pointer-events-none absolute inset-0 rounded-full border-2 border-white shadow-[0_0_0_400px_rgb(0_0_0/55%)]" />
          </div>
        </div>
        <div className="mt-3.5 mb-4.5 flex h-8 items-center gap-2.5 max-sm:h-11">
          <Button
            variant="ghost"
            size="icon-sm"
            className="max-sm:size-11"
            aria-label={t("prefs.photoZoomOut")}
            onClick={() => zoomTo((zoom) => zoom - STEP)}
          >
            <MinusIcon />
          </Button>
          <Slider.Root
            min={1}
            max={ZOOM_MAX}
            step={0.01}
            value={[frame.zoom]}
            onValueChange={([zoom = 1]) => zoomTo(() => zoom)}
            className="relative flex h-full flex-1 touch-none items-center"
          >
            <Slider.Track className="relative h-1 flex-1 rounded-full bg-input">
              <Slider.Range className="absolute h-full rounded-full bg-primary" />
            </Slider.Track>
            <Slider.Thumb
              aria-label={t("prefs.photoZoom")}
              className="block size-4.5 rounded-full border-2 border-popover bg-primary focus-visible:ring-3 focus-visible:ring-ring/50 max-sm:size-6"
            />
          </Slider.Root>
          <Button
            variant="ghost"
            size="icon-sm"
            className="max-sm:size-11"
            aria-label={t("prefs.photoZoomIn")}
            onClick={() => zoomTo((zoom) => zoom + STEP)}
          >
            <PlusIcon />
          </Button>
        </div>
        {failed && (
          <p role="alert" className="-mt-1 mb-4 text-sm text-danger">
            {t("prefs.photoSaveFailed")}
          </p>
        )}
        <div className="grid grid-cols-2 gap-2 sm:flex sm:items-center">
          <Button
            variant="outline"
            className="h-9 px-4 max-sm:col-span-2 max-sm:h-12 sm:mr-auto"
            disabled={saving}
            onClick={pickAnother}
          >
            {t("prefs.photoPick")}
          </Button>
          <Button
            variant="outline"
            className="h-9 px-4 max-sm:h-12"
            disabled={saving}
            onClick={close}
          >
            {t("prefs.cancel")}
          </Button>
          <Button
            className="h-9 px-4 font-semibold max-sm:h-12"
            disabled={saving}
            onClick={() => void send()}
          >
            {t(failed ? "prefs.retry" : "prefs.save")}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
