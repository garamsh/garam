import { SeatsProvider } from "@garam/design/seats/env";
import { SeatsScreen } from "@garam/design/seats/screen";
import { useMemo } from "react";

import type { Core } from "./place";
import { seatsPort, useSeatsEnv } from "./seatsPort";

// The organization's seats for members' bots (ADR-0394), the screen the
// web draws too.
export function Seats({ core, org }: { core: Core; org: string }) {
  const env = useSeatsEnv();
  const port = useMemo(() => seatsPort(core), [core]);
  return (
    <SeatsProvider env={env}>
      <SeatsScreen port={port} org={org} />
    </SeatsProvider>
  );
}
