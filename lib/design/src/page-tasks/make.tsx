import { NewTask } from "../task-pages/new-task";
import type { Unshared } from "../task-pages/model";
import type { PageTaskPort } from "./port";

/**
 * A task written about a page, which it links, in the window every task
 * is written in. What was written stays while the window is closed,
 * until the task is made or given up, so keep it mounted for its page.
 */
export function MakeTask({
  port,
  page,
  open,
  close,
  made,
}: {
  port: PageTaskPort;
  page: { link: string; title: string };
  open: boolean;
  close: () => void;
  // Told the task's ID and the pages to ask about sharing.
  made: (task: string, unshared: readonly Unshared[]) => void;
}) {
  return (
    <NewTask port={port} links={[page]} open={open} close={close} made={made} />
  );
}
