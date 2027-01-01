import type { PageTaskEnv } from "@garam/design/cowork/env/env";
import type { CoworkPort } from "@garam/design/cowork/port/port";
import type { ReactNode } from "react";

import type { CoworkCore } from "../core/coworkCore";

// What a space's documents hand to whatever gives them their tasks, and
// get back around their screen. The app fills it: this folder does not
// reach the tasks' own.
export interface TaskFrameOf {
  core: CoworkCore;
  // The organization's id, empty for the person's own space.
  space: string;
  spaceName: string;
  pages: Pick<CoworkPort, "getPage">;
  titleOf: (page: string) => string | undefined;
  openPage: (page: string) => void;
  // Draws the screen, with no tasks where the core keeps none.
  children: (tasks: PageTaskEnv | undefined) => ReactNode;
}

export type TaskFrame = (of: TaskFrameOf) => ReactNode;
