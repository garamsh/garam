import { useCallback, useEffect, useRef, useState } from "react";

import { useEnv } from "../env/env";
import type { Block, Question, Task } from "../port/model";

interface Read {
  page: string;
  tasks: Map<string, Task>;
  // Whether they were read, so that one missing is one left out.
  whole: boolean;
  questions?: Map<string, Question>;
  failed: boolean;
}

const none = (page: string): Read => ({
  page,
  tasks: new Map(),
  whole: false,
  failed: false,
});

// The tasks and the questions the lines of a page name, read once for
// the body and again when it names others, when one of them changed here
// and when the person comes back to the app. Nothing is read where the
// app has no tasks or the body names none.
export function usePageTasks(page: string, blocks: Block[]) {
  const port = useEnv().tasks?.port;
  const [read, setRead] = useState(() => none(page));
  const turn = useRef(0);
  // The tasks changed here since a read began, which it says less of.
  const since = useRef(new Map<string, Task>());

  const named = (type: Block["type"]) =>
    [
      ...new Set(
        blocks.flatMap((b) => (b.type === type && b.ref ? [b.ref] : [])),
      ),
    ].join(" ");
  const pages = named("page");
  const asked = named("question");

  const reread = useCallback(async () => {
    if (!port || (!pages && !asked)) return;
    const mine = ++turn.current;
    since.current = new Map();
    try {
      const [tasks, questions] = await Promise.all([
        pages ? port.listPageTasks(page) : [],
        asked ? port.listQuestions(page) : [],
      ]);
      // An answer that comes after a later one's says less.
      if (mine !== turn.current) return;
      setRead({
        page,
        tasks: new Map([
          ...tasks.map((x) => [x.page, x] as const),
          ...since.current,
        ]),
        whole: true,
        questions: new Map(questions.map((x) => [x.id, x])),
        failed: false,
      });
    } catch {
      if (mine === turn.current)
        setRead((was) => ({
          ...(was.page === page ? was : none(page)),
          failed: true,
        }));
    }
  }, [port, page, pages, asked]);

  useEffect(() => {
    const again = () => void reread();
    const first = setTimeout(again);
    addEventListener("focus", again);
    return () => {
      clearTimeout(first);
      removeEventListener("focus", again);
    };
  }, [reread]);

  // A task as a change made here left it.
  const put = useCallback(
    (task: Task) => {
      since.current.set(task.page, task);
      setRead((was) => {
        const now = was.page === page ? was : none(page);
        return { ...now, tasks: new Map(now.tasks).set(task.page, task) };
      });
    },
    [page],
  );

  const now = read.page === page ? read : none(page);
  return { ...now, reread, put };
}
