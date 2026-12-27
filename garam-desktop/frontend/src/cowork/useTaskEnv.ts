import type { TaskEnv } from "@garam/design/cowork/env/env";
import type { CoworkPort } from "@garam/design/cowork/port/port";
import { type RefObject, useMemo } from "react";

import type { CoworkCore } from "../core/coworkCore";
import { useT } from "../i18n";
import type { Word } from "../messages.en";
import { answeredInTime, taskPort } from "../core/tasks";

// What the shared task screens ask of the app for one space, undefined
// where the core keeps no tasks. Its port stays the same one while the
// space does.
export function useTaskEnv(
  core: CoworkCore,
  space: string,
  open: RefObject<(page: string) => void>,
  pages: Pick<CoworkPort, "getPage" | "listPages">,
): TaskEnv | undefined {
  const t = useT();
  const port = useMemo(
    () =>
      core.tasks && {
        ...taskPort(core.tasks, space, (page) => open.current(page)),
        getPage: (id: string) => answeredInTime(pages.getPage(id)),
        listPages: (...args: Parameters<CoworkPort["listPages"]>) =>
          answeredInTime(pages.listPages(...args)),
      },
    [core, space],
  );
  return (
    port && {
      port,
      t: (word, vars) => t(`cowork.task.${word}` as Word, vars),
    }
  );
}
