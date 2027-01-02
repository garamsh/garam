import { type ReactNode, useEffect, useState } from "react";

import type { Core, Engine } from "../core/place";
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
  onInstalled: () => void;
  frame: (row: ReactNode) => ReactNode;
  install: ReactNode;
}) {
  // Null where the person installs it, and absent until that is known.
  const [fetched, setFetched] = useState<Engine | null>();
  useEffect(() => {
    let current = true;
    port.engines().then(
      (all) => {
        const engine = all.find((one) => one.id === harness);
        if (current) setFetched(engine?.fetched ? engine : null);
      },
      () => current && setFetched(null),
    );
    return () => {
      current = false;
    };
  }, [port, harness]);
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
