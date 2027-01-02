import type { ComponentProps } from "react";

import { TasksPage } from "../tasks/TasksPage";
import type { Head } from "./Head";

// Cowork's "Tasks" tab: the tasks under the frame's head.
export function CoworkTasks({
  head,
  ...page
}: { head: Head } & ComponentProps<typeof TasksPage>) {
  return (
    <>
      {head()}
      <div className="flex min-h-0 flex-1 flex-col">
        <TasksPage {...page} board />
      </div>
    </>
  );
}
