import type { CommentEnv } from "@garam/design/cowork/env/env";
import type { CoworkPort } from "@garam/design/cowork/port/port";
import { type RefObject, useMemo } from "react";

import { commentPort, type UnreadComments } from "../core/comments";
import type { CoworkCore } from "../core/coworkCore";
import { useT } from "../i18n";
import type { Word } from "../messages.en";

// What the shared comment screens ask of the app for one space,
// undefined where the core keeps no comments. Its port stays the same
// one while the space does.
export function useCommentEnv(
  core: CoworkCore,
  space: string,
  open: RefObject<(page: string, comment: string) => void>,
  roleOn: CoworkPort["roleOn"],
  told?: RefObject<(page: string, unread: UnreadComments) => void>,
): CommentEnv | undefined {
  const t = useT();
  const port = useMemo(
    () =>
      core.comments &&
      core.tasks && {
        ...commentPort(
          core.comments,
          core.tasks,
          space,
          (page, comment) => open.current(page, comment),
          (page, unread) => told?.current(page, unread),
        ),
        roleOn,
      },
    [core, space],
  );
  return (
    port && {
      port,
      t: (word, vars) => t(`cowork.${word}` as Word, vars),
    }
  );
}
