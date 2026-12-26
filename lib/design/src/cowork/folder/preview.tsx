import { FileIcon, FileTextIcon, FolderIcon } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";

import { useEnv } from "../env/env";
import { Boundary, View } from "../files/file-line";
import type { FileAbout } from "../files/port";
import { RENDERERS, rendererOf, type Renderer } from "../files/registry";
import type { Page } from "../port/model";
import { enter } from "./gate";
import { kindOf } from "./kinds";

// A file past this is its icon.
export const MOST = 10 * 1024 * 1024;
// A preview that says nothing for this long gives its place back.
const PATIENCE = 15_000;
const LINES = 8;

function Icon({ item }: { item: Page }) {
  const kind = kindOf(item);
  const Drawn =
    kind === "folder" ? FolderIcon : item.file ? FileIcon : FileTextIcon;
  return <Drawn aria-hidden className="size-8 text-muted-foreground" />;
}

// Whether the box is, or has been, on the screen.
function useSeen() {
  const box = useRef<HTMLDivElement>(null);
  const [seen, setSeen] = useState(
    () => typeof IntersectionObserver === "undefined",
  );
  useEffect(() => {
    if (seen || !box.current) return;
    const watch = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting)) setSeen(true);
    });
    watch.observe(box.current);
    return () => watch.disconnect();
  }, [seen]);
  return [box, seen] as const;
}

// The picture of a card, read only once it is on the screen and drawn
// where it is (ADR-0440 decision 4): a picture, a PDF's first page, a
// web page from its isolated origin, or the start of a page's words.
// Anything else is its icon.
export function Preview({
  item,
  peek,
  counted,
}: {
  item: Page;
  // The start of a page's words; absent where the app reads none.
  peek?: (id: string) => Promise<string>;
  // Told how many pages a PDF has.
  counted: (pages: number) => void;
}) {
  const { files: port, renderers = RENDERERS } = useEnv();
  const [box, seen] = useSeen();
  const [file, setFile] = useState<{ about: FileAbout; by: Renderer }>();
  const [words, setWords] = useState<string>();
  const [failed, setFailed] = useState(false);
  const leave = useRef<() => void>(undefined);
  const done = useCallback(() => leave.current?.(), []);
  const fail = useCallback(() => {
    setFailed(true);
    done();
  }, [done]);
  const at = useCallback(
    (_: number, count: number) => {
      counted(count);
      done();
    },
    [counted, done],
  );

  const kind = kindOf(item);
  // Asked as they stand when the reading starts: an app passes new
  // ones at each render, which reads nothing again.
  const latest = useRef({ peek, renderers });
  useEffect(() => {
    latest.current = { peek, renderers };
  });
  const id = item.id;
  const isFile = !!item.file;
  const reads = item.file
    ? !!port && item.file.size <= MOST
    : kind === "page" && !!peek;

  useEffect(() => {
    if (!seen || !reads) return;
    let current = true;
    let timer: ReturnType<typeof setTimeout>;
    const out = enter(() => {
      timer = setTimeout(done, PATIENCE);
      const read = async () => {
        const { peek, renderers } = latest.current;
        if (!isFile) {
          const start = await peek!(id);
          if (current) setWords(start);
          return done();
        }
        const about = await port!.about(id);
        if (!current) return;
        const by = about && rendererOf(renderers, about);
        const shown =
          by &&
          (by.preview || (kind === "web" && port!.viewAddress !== undefined));
        if (about && by && shown) setFile({ about, by });
        else done();
      };
      read().catch(() => current && fail());
    });
    leave.current = () => {
      clearTimeout(timer);
      out();
    };
    return () => {
      current = false;
      clearTimeout(timer);
      out();
    };
    // A file's next version has another size, and is read again.
  }, [seen, reads, id, isFile, kind, item.at, port, done, fail]);

  const drawn = file && !failed;
  return (
    <div
      ref={box}
      aria-hidden
      // A picture or a frame says it is read; neither event bubbles.
      onLoadCapture={done}
      className="pointer-events-none flex h-44 items-center justify-center overflow-hidden rounded-t-xl bg-muted/40"
    >
      {drawn ? (
        <div className="size-full overflow-hidden">
          <Boundary fail={fail}>
            <View
              renderer={file.by}
              file={file.about}
              port={port!}
              large={false}
              framed
              at={at}
              fail={fail}
            />
          </Boundary>
        </div>
      ) : words ? (
        <p className="size-full overflow-hidden px-4 pt-4 text-xs whitespace-pre-line text-muted-foreground">
          {words.split("\n").slice(0, LINES).join("\n")}
        </p>
      ) : (
        <Icon item={item} />
      )}
    </div>
  );
}
