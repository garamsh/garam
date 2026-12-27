import { cn } from "../../../lib/class-names";
import type { FileViewProps } from "../registry";
import { Rest, useStart } from "./start";

const MOST = 1024 * 1024;

function Lines({
  file,
  port,
  large,
  fail,
  className,
}: FileViewProps & { className: string }) {
  const start = useStart(port, file, MOST, fail);
  if (!start) return null;
  return (
    <>
      <pre
        tabIndex={0}
        aria-label={file.name}
        className={cn(
          "overflow-auto rounded-md bg-muted/50 p-3 text-sm",
          large ? "max-h-[70vh]" : "max-h-80",
          className,
        )}
      >
        {start.text}
      </pre>
      <Rest cut={start.cut} />
    </>
  );
}

export const Text = (props: FileViewProps) => (
  <Lines {...props} className="font-sans break-words whitespace-pre-wrap" />
);

export const Code = (props: FileViewProps) => (
  <Lines {...props} className="font-mono" />
);

// The source of a document that would be drawn, its long lines wrapped.
export const Source = (props: FileViewProps) => (
  <Lines {...props} className="font-mono break-all whitespace-pre-wrap" />
);
