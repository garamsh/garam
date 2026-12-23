import { Button } from "@garam/design/ui/button";
import { useCallback } from "react";

import { useT } from "./i18n";
import type { Word } from "./messages.en";
import type { Core } from "./place";
import { useRead } from "./useRead";

const SETUP: Record<string, Word> = {
  pending: "computers.setupPending",
  provisioned: "computers.setupProvisioned",
  ready: "computers.setupReady",
  failed: "computers.setupFailed",
};

const CONNECTION: Record<string, Word> = {
  connected: "computers.connected",
  disconnected: "computers.disconnected",
  unknown: "computers.unknown",
};

const day = (at: string) => new Date(at).toLocaleDateString();

// What the organization holds to run bots on: the clusters registered
// in it and the bots recorded in it, each with how it stands. Read,
// never changed.
export function Computers({
  core,
  org,
  orgBots,
}: {
  core: Pick<Core, "computers">;
  org: string;
  // Opens the organization's bots, where one is offered to it.
  orgBots: () => void;
}) {
  const t = useT();
  const { data, failure, refresh } = useRead(
    useCallback(() => core.computers(org), [core, org]),
  );
  return (
    <section
      aria-label={t("settings.computers")}
      className="flex flex-col gap-4 pt-2"
    >
      <div className="flex items-center gap-3">
        <h1 className="screen-title">{t("settings.computers")}</h1>
        <Button
          variant="outline"
          size="sm"
          className="ml-auto"
          onClick={orgBots}
        >
          {t("orgBots.command")}
        </Button>
        <Button variant="outline" size="sm" onClick={refresh}>
          {t("permissions.reload")}
        </Button>
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("computers.failed", { reason: failure })}
        </p>
      )}
      {data && (
        <>
          <section
            aria-label={t("computers.clusters")}
            className="flex flex-col gap-2"
          >
            <h2 className="text-sm font-semibold">{t("computers.clusters")}</h2>
            {data.clusters.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                {t("computers.noClusters")}
              </p>
            ) : (
              <ul className="divide-y rounded-xl border bg-card text-sm">
                {data.clusters.map((cluster) => (
                  <li
                    key={cluster.id}
                    className="flex flex-col gap-0.5 px-4 py-2.5"
                  >
                    <span className="flex items-center gap-3">
                      <span className="font-medium">{cluster.name}</span>
                      <span className="ml-auto text-xs text-muted-foreground">
                        {cluster.controlled
                          ? t("computers.controlled")
                          : t("computers.notControlled")}
                      </span>
                    </span>
                    {cluster.description && (
                      <span className="text-xs text-muted-foreground">
                        {cluster.description}
                      </span>
                    )}
                    <span className="text-xs text-muted-foreground">
                      {t("computers.registered", {
                        date: day(cluster.createdAt),
                      })}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </section>
          <section
            aria-label={t("computers.bots")}
            className="flex flex-col gap-2"
          >
            <h2 className="text-sm font-semibold">{t("computers.bots")}</h2>
            {data.bots.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                {t("computers.noBots")}
              </p>
            ) : (
              <ul className="divide-y rounded-xl border bg-card text-sm">
                {data.bots.map((bot) => (
                  <li
                    key={bot.id}
                    className="flex items-center gap-3 px-4 py-2.5"
                  >
                    <span className="font-medium">{bot.name || bot.id}</span>
                    <span className="ml-auto text-xs text-muted-foreground">
                      {t(SETUP[bot.provisioning] ?? "computers.setupPending")}
                      {" · "}
                      {t(CONNECTION[bot.runtime] ?? "computers.unknown")}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </>
      )}
    </section>
  );
}
