import { useEffect, useState } from "react";

import { useT } from "../i18n";
import type { Core } from "../core/place";

type Trouble = Awaited<ReturnType<Core["personalBotTrouble"]>>;

// What garam's record of the personal bots is missing, in a line each:
// a bot it holds none for, and a deleted bot whose record it still
// holds. Nothing shows while the record is whole, or cannot be read.
export function PersonalBotNotice({
  core,
  bots,
}: {
  core: Pick<Core, "personalBotTrouble">;
  // The bots listed, which a change of reads the record again.
  bots: readonly unknown[];
}) {
  const t = useT();
  const [trouble, setTrouble] = useState<Trouble>();
  useEffect(() => {
    let live = true;
    core.personalBotTrouble().then(
      (one) => live && setTrouble(one),
      () => live && setTrouble(undefined),
    );
    return () => {
      live = false;
    };
  }, [core, bots]);
  if (!trouble) return null;
  return (
    <>
      {trouble.undeclared.length > 0 && (
        <p role="status" className="text-sm text-muted-foreground">
          {t("personalBots.undeclared", {
            names: trouble.undeclared.join(", "),
          })}
        </p>
      )}
      {trouble.undeleted.length > 0 && (
        <p role="status" className="text-sm text-muted-foreground">
          {t("personalBots.undeleted", { names: trouble.undeleted.join(", ") })}
        </p>
      )}
    </>
  );
}
