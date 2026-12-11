import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import type { HubCore } from "./hub";
import { message } from "./message";
import { usePolled } from "./usePolled";

// The connectors of the owner, each with whether this bot has it.
// Adding or removing a connector is Settings › This PC.
export function BotConnectors({ core, bot }: { core: HubCore; bot: string }) {
  const { data: all, failure, refresh } = usePolled(core.connectors);
  const [busy, setBusy] = useState<string>();
  const [problem, setProblem] = useState<string>();

  const change = (id: string, has: boolean) => {
    setBusy(id);
    setProblem(undefined);
    (has ? core.takeBackConnector(id, bot) : core.giveConnector(id, bot))
      .catch((error: unknown) =>
        setProblem(
          `Couldn’t ${has ? "take it back" : "give it"}: ${message(error)}`,
        ),
      )
      .finally(() => {
        setBusy(undefined);
        refresh();
      });
  };

  return (
    <div className="flex flex-col gap-3">
      {(failure || problem) && (
        <p role="alert" className="text-xs text-danger">
          {problem ?? `Couldn’t read the connectors: ${failure}`}
        </p>
      )}
      {all?.length === 0 && (
        <p className="text-sm text-muted-foreground">No connectors yet.</p>
      )}
      {all && all.length > 0 && (
        <ul
          aria-label="Connectors"
          className="divide-y rounded-xl border bg-card"
        >
          {all.map((one) => {
            const has = (one.bots ?? []).includes(bot);
            return (
              <li
                key={one.id}
                className="flex items-center gap-3 px-4 py-3 text-sm"
              >
                <span className="min-w-0 flex-1 truncate font-semibold">
                  {one.name}
                </span>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy === one.id}
                  aria-label={`${has ? "Take back" : "Give"} ${one.name}`}
                  onClick={() => change(one.id, has)}
                >
                  {has ? "Take back" : "Give"}
                </Button>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
