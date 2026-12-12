import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { useT } from "./i18n";
import { message } from "./message";
import type { Core } from "./place";
import { usePolled } from "./usePolled";

// The bots still declared on the default cluster that this PC no longer
// holds, which no bot's screen can take off. Where there are none, or
// the person is signed out, nothing shows.
export function ClusterLeftBehind({
  core,
  bots,
}: {
  core: Core;
  bots: string[];
}) {
  const t = useT();
  const { data, refresh } = usePolled(core.clusterBots);
  const [failure, setFailure] = useState<string>();
  const left = (data ?? []).filter((b) => !bots.includes(b.name));
  if (left.length === 0) return null;

  const takeOff = async (name: string) => {
    try {
      await core.removeFromCluster(name);
      refresh();
      setFailure(undefined);
    } catch (error) {
      setFailure(t("botCluster.removeFailed", { reason: message(error) }));
    }
  };

  return (
    <section
      aria-label={t("botCluster.leftTitle")}
      className="mt-6 flex flex-col gap-2 text-sm"
    >
      <h2 className="font-semibold">{t("botCluster.leftTitle")}</h2>
      {left.map((b) => (
        <div
          key={b.name}
          className="flex flex-wrap items-center justify-between gap-2"
        >
          <span>{t("botCluster.left", { name: b.name })}</span>
          <Button
            variant="outline"
            size="sm"
            onClick={() => void takeOff(b.name)}
          >
            {t("botCluster.leftTakeOff", { name: b.name })}
          </Button>
        </div>
      ))}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </section>
  );
}
