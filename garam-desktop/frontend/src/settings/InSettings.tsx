import { SettingsProvider } from "@garam/design/settings/env";
import { useMemo } from "react";

import { useT } from "../i18n";

// Gives a shared settings screen this app's words.
export function InSettings({ children }: { children: React.ReactNode }) {
  const t = useT();
  const env = useMemo(() => ({ t }), [t]);
  return <SettingsProvider env={env}>{children}</SettingsProvider>;
}
