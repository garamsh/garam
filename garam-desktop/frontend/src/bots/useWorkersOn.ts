import { useEffect, useState } from "react";

import type { Core } from "../core/place";

// Whether this app lets bots start workers. It is asked once: the app
// says the same for as long as it runs. Until it says so, and where it
// cannot be read, nothing of workers shows.
export function useWorkersOn(core: Pick<Core, "workersOn">) {
  const [on, setOn] = useState(false);
  useEffect(() => {
    let current = true;
    core.workersOn().then(
      (answer) => current && setOn(answer),
      () => {},
    );
    return () => {
      current = false;
    };
  }, [core]);
  return on;
}
