import { useEffect, useState } from "react";

import { useT } from "./i18n";
import type { Core } from "./place";

// The names the clouds' makers give them.
const NAMES: Record<string, string> = {
  bedrock: "Amazon Bedrock",
  vertex: "Google Vertex AI",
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
      {t("aiAccounts.cloudComing", { cloud: NAMES[id] ?? id })}
    </p>
  ));
}
