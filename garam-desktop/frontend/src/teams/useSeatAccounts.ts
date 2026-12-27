import type { SeatAccount } from "@garam/design/seats/accept-dialog";
import { modelLabel } from "@garam/design/lib/models";
import { useCallback } from "react";

import { accountName, engineName } from "../auth/accounts";
import { useT } from "../i18n";
import type { Core } from "../core/place";
import { usePolled } from "../lib/usePolled";

export type SeatAccountsCore = Pick<
  Core,
  "listAccounts" | "engines" | "daemonStatus"
>;

// The engines a seat's bot runs on (ADR-0394 decision 8).
const SEAT_ENGINES = ["claude-code", "codex"];

// The accounts of this PC a seat's bot may run on, each named by its
// engine and its own ID, and whether this PC is in developer mode.
export function useSeatAccounts(core: SeatAccountsCore) {
  const t = useT();
  const read = useCallback(async () => {
    const [engines, daemon, ...answers] = await Promise.all([
      core.engines(),
      core.daemonStatus(),
      ...SEAT_ENGINES.map((harness) => core.listAccounts(harness)),
    ]);
    const accounts: SeatAccount[] = SEAT_ENGINES.flatMap((harness, at) =>
      (answers[at].accounts ?? [])
        .filter((one) => one.state !== "missing" && one.state !== "expired")
        .map((one) => ({
          id: `${harness}:${one.id}`,
          name: `${engineName(harness)} ${accountName(one, t)}`,
          subscription: harness === "codex" && one.kind === "subscription",
          models: (
            engines.find((engine) => engine.id === harness)?.models ?? []
          ).map((model) => ({
            id: model.id,
            name: modelLabel(model.id).name,
          })),
        })),
    );
    // A daemon too old to list accounts has not said there are none.
    const older = answers.find((answer) => answer.state === "daemonOlder");
    if (older && accounts.length === 0) throw new Error(older.detail);
    return {
      accounts,
      developerMode:
        daemon.status.developerModeKnown && daemon.status.developerMode,
    };
  }, [core, t]);
  return usePolled(read);
}
