import { FileTextIcon, LockIcon, XIcon } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";

import { Bar } from "../components/rows-loading";
import { cn } from "../lib/class-names";
import { Button } from "../ui/button";
import type { LinkPreview } from "./model";

type Read = { links: readonly LinkPreview[] } | { failed: unknown } | undefined;

const line = "flex h-10 w-full items-center gap-2 border-t text-left text-sm";

export interface DocumentWords {
  loading: string;
  retry: string;
  hidden: string;
  // How many pages cannot be seen, where more than one.
  hiddenMany: (count: number) => string;
}

// The pages a task or card links, read as they are shown. Those the
// reader may not see are said once, together. `of` names what links
// them: they are read again when it changes.
export function Documents({
  of,
  load,
  open,
  why,
  words,
  head,
  remove,
}: {
  of: string;
  load: () => Promise<readonly LinkPreview[]>;
  open: (link: string) => void;
  why: (error: unknown) => string;
  words: DocumentWords;
  // What stands over the list, told how many links there are.
  head?: (count: number) => ReactNode;
  // Takes a page off the list, where the reader may.
  remove?: { label: (title: string) => string; run: (link: string) => void };
}) {
  const [read, setRead] = useState<Read>(undefined);
  const [tries, setTries] = useState(0);
  // The caller's read is a new function each draw; only `of` and a
  // retry read again.
  const latest = useRef(load);
  useEffect(() => {
    latest.current = load;
  });
  useEffect(() => {
    let gone = false;
    latest.current().then(
      (links) => !gone && setRead({ links }),
      (failed) => !gone && setRead({ failed }),
    );
    return () => {
      gone = true;
    };
  }, [of, tries]);
  if (!read)
    return (
      <div role="status" aria-busy className="mt-6">
        <span className="sr-only">{words.loading}</span>
        <Bar className="h-4 w-2/5" />
      </div>
    );
  if ("failed" in read)
    return (
      <div role="alert" className="mt-6 flex items-center gap-2 text-sm">
        <span className="text-muted-foreground">{why(read.failed)}</span>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => {
            setRead(undefined);
            setTries((n) => n + 1);
          }}
        >
          {words.retry}
        </Button>
      </div>
    );
  if (read.links.length === 0) return head ? <>{head(0)}</> : null;
  const hidden = read.links.filter((one) => one.state === "hidden").length;
  return (
    <>
      {head?.(read.links.length)}
      <ul className={cn("flex flex-col border-b", !head && "mt-6")}>
        {read.links
          .filter((one) => one.state !== "hidden")
          .map((one) => (
            <li key={one.link} className="flex items-center gap-1">
              <button
                type="button"
                className={`${line} min-w-0 outline-none hover:bg-muted/60 focus-visible:ring-3 focus-visible:ring-ring/50`}
                onClick={() => open(one.link)}
              >
                <FileTextIcon
                  aria-hidden
                  className="size-4 shrink-0 text-muted-foreground"
                />
                <span className="truncate">{one.title ?? one.link}</span>
              </button>
              {remove && (
                <Button
                  variant="ghost"
                  size="icon-sm"
                  className="shrink-0 text-muted-foreground"
                  aria-label={remove.label(one.title ?? one.link)}
                  onClick={() => remove.run(one.link)}
                >
                  <XIcon aria-hidden />
                </Button>
              )}
            </li>
          ))}
        {hidden > 0 && (
          <li className={`${line} text-muted-foreground`}>
            <LockIcon aria-hidden className="size-4 shrink-0" />
            {hidden > 1 ? words.hiddenMany(hidden) : words.hidden}
          </li>
        )}
      </ul>
    </>
  );
}
