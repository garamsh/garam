import { createContext, type ReactNode, useCallback, useContext } from "react";

import { useLocale, useT } from "../i18n";

// The places of the help page the app opens, by the page's anchors.
export const HELP = {
  signIn: "ai-sign-in",
  signInCode: "ai-sign-in-code",
  botStuck: "bot-stuck",
  contact: "contact",
} as const;

export type HelpPlace = (typeof HELP)[keyof typeof HELP];

// The address carries the language and the place, and nothing of the
// person, the bot or the failure.
export const helpUrl = (web: string, korean: boolean, place?: HelpPlace) =>
  `${web}/help${korean ? "/ko" : ""}${place ? `#${place}` : ""}`;

// Opens the help page, at a place of it where one is named.
export const HelpOpener = createContext<(place?: HelpPlace) => void>(() => {});

export function HelpProvider({
  core,
  children,
}: {
  core: {
    web: () => Promise<string>;
    openLink: (url: string) => void | Promise<unknown>;
  };
  children: ReactNode;
}) {
  const korean = useLocale().startsWith("ko");
  const open = useCallback(
    (place?: HelpPlace) => {
      void core.web().then((web) => core.openLink(helpUrl(web, korean, place)));
    },
    [core, korean],
  );
  return <HelpOpener.Provider value={open}>{children}</HelpOpener.Provider>;
}

// The link beside a failure the help page has an answer to.
export function HelpLink({ place }: { place: HelpPlace }) {
  const t = useT();
  const open = useContext(HelpOpener);
  return (
    <button
      type="button"
      className="self-start text-xs text-muted-foreground underline underline-offset-2"
      onClick={() => open(place)}
    >
      {t("help.get")}
    </button>
  );
}
