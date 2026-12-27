import { BotsProvider } from "@garam/design/bots/env";
import { type ReactNode, useMemo } from "react";

import { useT } from "../i18n";

// The words the shared bot screens draw, from this app's messages.
export function BotWords({ children }: { children: ReactNode }) {
  const t = useT();
  const env = useMemo(() => ({ t }), [t]);
  return <BotsProvider env={env}>{children}</BotsProvider>;
}
