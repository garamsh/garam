import { useEffect, useRef, useState } from "react";

import { useEnv } from "../env/env";
import { refusalOf } from "../port/port";

// What the port answers for the pages a body names and the app holds
// nothing of: a page's title, or null for one the person may not read.
// The app's tree leaves out the pages under a task, so that it knows
// none says nothing about access. One not answered yet is absent.
export function useOpened(refs: string[]): Map<string, string | null> {
  const getPage = useEnv().pageTasks?.getPage;
  const [answers, setAnswers] = useState(
    () => new Map<string, string | null>(),
  );
  const asked = useRef(new Set<string>());
  const wanted = refs.join(" ");

  useEffect(() => {
    if (!getPage || !wanted) return;
    let current = true;
    const answer = (ref: string, title: string | null) =>
      setAnswers((was) => new Map(was).set(ref, title));
    const ask = async () => {
      // One after another: a body may name many.
      for (const ref of wanted.split(" ")) {
        if (!current) return;
        if (asked.current.has(ref)) continue;
        asked.current.add(ref);
        try {
          answer(ref, (await getPage(ref)).title);
        } catch (error) {
          const none =
            error instanceof Error && "status" in error && error.status === 404;
          if (none || refusalOf(error) === "denied") answer(ref, null);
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
  }, [getPage, wanted]);
  return answers;
}
