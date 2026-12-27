import { type ReactNode, useCallback } from "react";

import { useT } from "../i18n";
import type { Word } from "../messages.en";
import type { Core } from "../core/place";
import { useRead } from "../lib/useRead";

// Why a bot declared to an organization cannot answer, in one line, as
// its cluster last told the organization. A bot that is as it should be
// is said nothing of, and so is one the organization does not tell this
// person about. A read that fails says so.
export function ClusterState({
  core,
  org,
  id,
}: {
  core: Pick<Core, "computers">;
  org: string;
  // The declaration's id.
  id: string;
}) {
  const t = useT();
  const read = useRead(useCallback(() => core.computers(org), [core, org]));
  if (read.failure !== undefined && !read.data)
    return <Line>{t("botState.unread")}</Line>;
  const bot = read.data?.bots.find((one) => one.id === id);
  if (!bot) return null;
  const why: Word | undefined =
    bot.provisioning === "failed"
      ? "botState.failed"
      : bot.provisioning === "pending"
        ? "botState.pending"
        : bot.runtime === "disconnected"
          ? "botState.disconnected"
          : bot.provisioning === "provisioned"
            ? "botState.notRunning"
            : undefined;
  return why ? <Line>{t(why)}</Line> : null;
}

function Line({ children }: { children: ReactNode }) {
  return (
    <p role="status" className="px-5 pt-3 text-sm text-muted-foreground">
      {children}
    </p>
  );
}
