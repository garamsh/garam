import { useCallback, useEffect, useRef, useState } from "react";

import { refusalOf } from "../port/port";
import type { FileAbout, FilePort } from "./port";

// What the port says of the pages a body names: the file a page holds,
// or null for a page that holds none or that the person may not read.
// One not answered yet is absent.
export function useFiles(port: FilePort | undefined, refs: string[]) {
  const [files, setFiles] = useState(() => new Map<string, FileAbout | null>());
  const asked = useRef(new Set<string>());
  const wanted = refs.join(" ");

  const put = useCallback((ref: string, file: FileAbout | null) => {
    asked.current.add(ref);
    setFiles((was) => new Map(was).set(ref, file));
  }, []);

  useEffect(() => {
    if (!port || !wanted) return;
    let current = true;
    const ask = async () => {
      // One after another: a body may name many.
      for (const ref of wanted.split(" ")) {
        if (!current) return;
        if (asked.current.has(ref)) continue;
        asked.current.add(ref);
        try {
          put(ref, await port.about(ref));
        } catch (error) {
          const none =
            error instanceof Error && "status" in error && error.status === 404;
          if (none || refusalOf(error) === "denied") put(ref, null);
          // Not read is not refused: it is asked again another time.
          else asked.current.delete(ref);
        }
      }
    };
    // One that was not read is asked for as the person comes back.
    const again = () => void ask();
    addEventListener("focus", again);
    void ask();
    return () => {
      current = false;
      removeEventListener("focus", again);
    };
  }, [port, wanted, put]);
  return { files, put };
}
