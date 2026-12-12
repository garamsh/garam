import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { useT } from "./i18n";
import { message } from "./message";
import type { Core } from "./place";
import { usePolled } from "./usePolled";

// What a bot of this PC leaves behind when a cluster takes it, as the
// core names it, each with its words.
const STAYED = {
  hub: "botCluster.hub",
  tools: "botCluster.tools",
  secrets: "botCluster.secrets",
  services: "botCluster.services",
  accounts: "botCluster.accounts",
  workspace: "botCluster.workspace",
} as const;

// Where a bot lives: on this PC as it is, or also on the person's own
// instance of the default cluster, isolated there. Placing sends the
// bot's settings and says what a cluster cannot host; the bot of this
// PC is not changed.
export function BotCluster({ core, bot }: { core: Core; bot: string }) {
  const t = useT();
  const signedIn = usePolled(core.signedIn);
  const placed = usePolled(core.clusterBots);
  const [failure, setFailure] = useState<string>();
  const [working, setWorking] = useState(false);
  const [said, setSaid] = useState<{ done: string; stayed: string[] }>();
  const here = placed.data?.some((b) => b.name === bot) ?? false;

  const run = async (
    act: () => Promise<{ done: string; stayed: string[] }>,
    failed: "botCluster.placeFailed" | "botCluster.removeFailed",
  ) => {
    setWorking(true);
    try {
      setSaid(await act());
      placed.refresh();
      setFailure(undefined);
    } catch (error) {
      setFailure(t(failed, { reason: message(error) }));
    } finally {
      setWorking(false);
    }
  };

  const place = () =>
    run(async () => {
      const answer = await core.placeOnCluster(bot);
      return { done: t("botCluster.placed"), stayed: answer.notHosted ?? [] };
    }, "botCluster.placeFailed");
  const remove = () =>
    run(async () => {
      await core.removeFromCluster(bot);
      return { done: t("botCluster.removed"), stayed: [] };
    }, "botCluster.removeFailed");

  return (
    <section
      aria-label={t("botCluster.title")}
      className="flex flex-col gap-3 text-sm"
    >
      <p>{t("botCluster.pc")}</p>
      {here && <p>{t("botCluster.cluster")}</p>}
      {signedIn.data === false ? (
        <p className="text-muted-foreground">{t("botCluster.signIn")}</p>
      ) : (
        <div className="flex flex-wrap gap-2">
          <Button
            variant="outline"
            size="sm"
            disabled={working || signedIn.data === undefined}
            onClick={() => void place()}
          >
            {t(here ? "botCluster.update" : "botCluster.place")}
          </Button>
          {here && (
            <Button
              variant="outline"
              size="sm"
              disabled={working}
              onClick={() => void remove()}
            >
              {t("botCluster.remove")}
            </Button>
          )}
        </div>
      )}
      {said && <p role="status">{said.done}</p>}
      {said && said.stayed.length > 0 && (
        <div className="text-xs text-muted-foreground">
          <p>{t("botCluster.stayed")}</p>
          <ul className="list-disc pl-5">
            {said.stayed.map((what) => (
              <li key={what}>
                {what in STAYED ? t(STAYED[what as keyof typeof STAYED]) : what}
              </li>
            ))}
          </ul>
        </div>
      )}
      <p className="text-xs text-muted-foreground">{t("botCluster.keeps")}</p>
      {placed.failure && signedIn.data !== false && (
        <p role="alert" className="text-xs text-danger">
          {t("botCluster.readFailed", { reason: placed.failure })}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </section>
  );
}
