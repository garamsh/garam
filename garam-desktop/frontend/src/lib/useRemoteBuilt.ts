import { useEffect, useState } from "react";

import type { Core } from "../core/place";

// Whether the core has remote use, which only a build made with it
// says: the call is refused elsewhere.
export function useRemoteBuilt(core: Core) {
  const [built, setBuilt] = useState(false);
  useEffect(() => {
    void core.remote?.built().then(setBuilt, () => setBuilt(false));
  }, [core]);
  return built;
}
