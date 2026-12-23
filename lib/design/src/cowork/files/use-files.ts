import { useCallback, useEffect, useRef, useState } from "react";

import { refusalOf } from "../port/port";
import type { FileAbout, FilePort } from "./port";

// What the port says of the pages a body names: the file a page holds,
// or null for a page that holds none or that the person may not read.
// One not answered yet is absent. Where `stamp` changes, each is asked
// again, and shows as it was until answered.
export function useFiles(
  port: FilePort | undefined,
  refs: string[],
  stamp?: number,
) {
  const [files, setFiles] = useState(() => new Map<string, FileAbout | null>());
  // Those whose asking failed, and how often all of them were asked again.
  const [failed, setFailed] = useState(() => new Set<string>());
  const [tries, setTries] = useState(0);
  // Those the person may not read, or that are not there: null in `files`
  // as a page that holds no file is.
  const [refused, setRefused] = useState(() => new Set<string>());
  const asked = useRef(new Set<string>());
  const stamped = useRef(stamp);
  const wanted = refs.join(" ");

  const put = useCallback((ref: string, file: FileAbout | null) => {
    asked.current.add(ref);
    setFiles((was) => new Map(was).set(ref, file));
    setFailed((was) => {
      if (!was.has(ref)) return was;
      const left = new Set(was);
      left.delete(ref);
      return left;
    });
  }, []);
  const again = useCallback(() => {
    setFailed(new Set());
    setRefused((was) => {
      for (const ref of was) asked.current.delete(ref);
      return new Set();
    });
    setTries((n) => n + 1);
  }, []);

  useEffect(() => {
    if (!port || !wanted) return;
    if (stamped.current !== stamp) {
      stamped.current = stamp;
      asked.current.clear();
    }
    let current = true;
    const ask = async () => {
      // One after another: a body may name many.
      for (const ref of wanted.split(" ")) {
        if (!current) return;
        if (asked.current.has(ref)) continue;
        asked.current.add(ref);
        try {
          const file = await port.about(ref);
          // An answer from before the stamp changed is out of date.
          if (stamped.current !== stamp) return;
          put(ref, file);
        } catch (error) {
          if (stamped.current !== stamp) return;
          const none =
            error instanceof Error && "status" in error && error.status === 404;
          if (none || refusalOf(error) === "denied") {
            setRefused((was) => new Set(was).add(ref));
            put(ref, null);
          }
          // Not read is not refused: it is asked again another time.
          else {
            asked.current.delete(ref);
            setFailed((was) => new Set(was).add(ref));
          }
        }
      }
    };
    // One that was not read is asked for as the person comes back.
    const back = () => void ask();
    addEventListener("focus", back);
    void ask();
    return () => {
      current = false;
      removeEventListener("focus", back);
    };
  }, [port, wanted, stamp, put, tries]);
  return { files, put, failed, refused, again };
}
