import { type TaskEnv, useEnv } from "../env/env";

// The app's tasks, for a part that is drawn only where it has them.
export function useTaskEnv(): TaskEnv {
  const { tasks } = useEnv();
  if (!tasks) throw new Error("a task's part in an app without tasks");
  return tasks;
}
