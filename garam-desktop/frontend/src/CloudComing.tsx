import { useEffect, useState } from "react";

import { useT } from "./i18n";
import type { Core } from "./place";

// The names the clouds' makers give them, each with the Korean object
// particle it is read with, which its Latin letters do not tell.
const CLOUDS: Record<string, { cloud: string; object: string }> = {
  bedrock: { cloud: "Amazon Bedrock", object: "을" },
  vertex: { cloud: "Google Vertex AI", object: "를" },
};

// Tells a person whose Claude Code runs on a cloud no bot can run on yet
// that the bots do not, beside where a login for them is chosen (bot ADR
// 0137).
export function CloudComing({
  core,
  className = "",
}: {
  core: Core;
  className?: string;
}) {
  const t = useT();
  const { clouds } = core;
  const [coming, setComing] = useState<string[]>([]);
  useEffect(() => {
    void clouds?.coming().then(setComing, console.error);
  }, [clouds]);
  return coming.map((id) => (
    <p
      key={id}
      role="note"
      className={`text-sm text-muted-foreground ${className}`}
    >
      {t(
        "aiAccounts.cloudComing",
        CLOUDS[id] ?? { cloud: id, object: "을(를)" },
      )}
    </p>
  ));
}
