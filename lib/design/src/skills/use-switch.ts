import { useState } from "react";

import { useEnv } from "./env";
import type { Skill, SkillsPort } from "./port";

// A skill's switch. Off is sent alone and always taken; on names the
// version that was seen.
export function useSwitch(port: SkillsPort, org: string, reload: () => void) {
  const { t, why } = useEnv();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const run = (skill: Skill, on: boolean) => {
    setBusy(true);
    setFailure(undefined);
    port
      .change(org, skill.id, on ? { on, seen: skill.version } : { on })
      .then(
        () => undefined,
        (error: unknown) =>
          setFailure(t("skills.failed", { reason: why(error) })),
      )
      .then(() => {
        setBusy(false);
        reload();
      });
  };
  return { busy, failure, run };
}
