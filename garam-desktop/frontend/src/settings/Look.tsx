import { LookSettings } from "@garam/design/settings/look";
import { useState } from "react";

import { useLanguage, useT } from "../i18n";
import { InSettings } from "./InSettings";
import { message } from "../lib/message";
import { chooseTheme, storedTheme } from "./theme";

// How the app looks and what language it speaks: the colour scheme is
// kept on this PC, the language with the account, or on this PC until
// one is signed in.
export function Look({ signedIn = true }: { signedIn?: boolean }) {
  const t = useT();
  const { language, choose } = useLanguage();
  const [theme, setTheme] = useState(storedTheme);
  const [failure, setFailure] = useState<string>();
  return (
    <InSettings>
      <LookSettings
        theme={theme}
        chooseTheme={(value) => {
          setTheme(value);
          chooseTheme(value);
        }}
        language={language}
        chooseLanguage={(value) => {
          setFailure(undefined);
          choose(value, signedIn).catch((error: unknown) =>
            setFailure(t("look.languageFailed", { reason: message(error, t) })),
          );
        }}
        failure={failure}
      />
    </InSettings>
  );
}
