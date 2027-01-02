import { type ReactNode, useCallback, useState } from "react";

import type { Core, Engine } from "../core/place";
import { useDaemonRead } from "../lib/useDaemonRead";
import { type FetchPort, GetEngine } from "./GetEngine";

export type InstallPort = FetchPort & Pick<Core, "engines">;

// What stands where an engine is lacked: the row that fetches it where
// garam fetches the engines, and otherwise how the person installs it.
export function InstallOrGet({
  port,
  harness,
  onInstalled,
  frame,
  install,
}: {
  port: InstallPort;
  harness: string;
  onInstalled: () => unknown;
  frame: (row: ReactNode) => ReactNode;
  install: ReactNode;
}) {
  // Null where the person installs it, and absent until that is known.
  const [fetched, setFetched] = useState<Engine | null>();
  // A place that does not answer is asked again: which of the two stands
  // here is not known until it does.
  useDaemonRead(
    useCallback(
      (current: () => boolean) =>
        port.engines().then((all) => {
          const engine = all.find((one) => one.id === harness);
          if (current()) setFetched(engine?.fetched ? engine : null);
        }),
      [port, harness],
    ),
  );
  if (fetched === undefined) return null;
  if (fetched === null) return install;
  return (
    <GetEngine
      port={port}
      engine={fetched}
      onInstalled={onInstalled}
      frame={frame}
    />
  );
}
