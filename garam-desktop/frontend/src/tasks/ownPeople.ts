import type { CoworkSpace } from "../core/coworkCore";
import type { WorkTaskCalls } from "../core/workTasks";

// Whom a task of the person's own may go to, with the person under the
// name every task says of them: the one they are signed in under.
export async function ownPeople(
  own: Pick<CoworkSpace, "people">,
  calls: Pick<WorkTaskCalls, "ownName">,
) {
  const [all, name] = await Promise.all([
    own.people(),
    // Not read, they keep this PC's name.
    (async () => calls.ownName())().catch(() => ""),
  ]);
  return name ? all.map((one) => (one.you ? { ...one, name } : one)) : all;
}
