import { CanvasEditor } from "./CanvasEditor";
import { canvasOf } from "./canvasDocument";
import type { CanvasImages } from "./canvasImages";

// What a canvas document holds where it does not read as a canvas: the
// text as it is, which nothing here writes over.
export function CanvasUnreadable({ content }: { content: string }) {
  return (
    <div className="flex flex-col gap-2">
      <p role="alert" className="text-xs text-danger">
        This canvas can’t be read.
      </p>
      <pre className="max-h-[32rem] overflow-auto rounded-xl border bg-card p-4 text-sm whitespace-pre-wrap break-words">
        {content}
      </pre>
    </div>
  );
}

// A canvas looked at, or the text it is where it does not read as one.
export function CanvasRead({
  content,
  images,
}: {
  content: string;
  images?: CanvasImages;
}) {
  const pages = canvasOf(content);
  return pages ? (
    <CanvasEditor pages={pages} images={images} />
  ) : (
    <CanvasUnreadable content={content} />
  );
}
