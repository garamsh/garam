import { cn } from "@garam/design/lib/utils";

import { useHeldScroll } from "@garam/design/hooks/use-held";
import { Advanced } from "./Advanced";
import type { Person } from "./account";
import { Automations } from "./Automations";
import { AiAccounts } from "./AiAccounts";
import { Connectors } from "./Connectors";
import { Groups } from "./Groups";
import { JoinOrg } from "./JoinOrg";
import { useT } from "./i18n";
import { Look } from "./Look";
import type { Word } from "./messages.en";
import { Notifications } from "./Notifications";
import type { Overview } from "./organization";
import { HubSettings } from "./HubSettings";
import type { Core } from "./place";
import { Profile } from "./Profile";
import { Secrets } from "./Secrets";
import { WorkspaceDefault } from "./WorkspaceDefault";

// Every section of Settings, in its words and in its order.
export const SECTIONS = {
  profile: "settings.profile",
  ai: "settings.ai",
  notifications: "settings.notifications",
  look: "settings.look",
  connectors: "settings.connectors",
  groups: "settings.groups",
  advanced: "settings.advanced",
} as const satisfies Record<string, Word>;

// A section, or "join": joining or making an organization, which the
// menu's + opens.
export type SettingsSection = keyof typeof SECTIONS | "join";

// Settings: its sections at the left and the chosen one beside them.
export function Settings({
  core,
  section: asked,
  show,
  overview,
  changed,
  account,
}: {
  core: Core;
  section: SettingsSection;
  show: (section: SettingsSection) => void;
  overview?: Overview;
  // The signed-in person, as the app holds them.
  account: {
    signedIn?: boolean;
    person?: Person;
    signIn: () => void;
    signOut: () => void;
    disconnect?: () => void;
    disconnected?: "revoked" | "unreached";
    rename: (name: string) => Promise<void>;
    deleteAccount?: () => Promise<void>;
  };
  // Called once the core has changed the organizations.
  changed: () => void;
}) {
  const scrolled = useHeldScroll({ org: "", screen: "settings", id: asked });
  const t = useT();
  return (
    // The sections stand in a column of their own against the menu,
    // and the chosen one beside them, as a list and what it opens do.
    <div className="flex min-h-0 flex-1">
      <nav
        aria-label={t("settings.nav")}
        className="flex w-52 shrink-0 flex-col gap-0.5 overflow-y-auto border-r px-2 pt-6"
      >
        {(Object.keys(SECTIONS) as (keyof typeof SECTIONS)[]).map((one) => (
          <button
            key={one}
            type="button"
            aria-current={one === asked ? "page" : undefined}
            onClick={() => show(one)}
            className={cn(
              "flex h-row-compact items-center rounded-md px-2 text-left text-sm hover:bg-accent",
              one === asked && "bg-accent font-semibold",
            )}
          >
            {t(SECTIONS[one])}
          </button>
        ))}
      </nav>
      <div
        ref={scrolled}
        className="min-w-0 flex-1 overflow-y-auto px-10 pt-8 pb-10"
      >
        <div className="mx-auto flex w-full max-w-3xl flex-col gap-4">
          {asked === "join" ? (
            // Joining is a page of its own, opened by the menu's +, so
            // it is not found under Advanced's other settings.
            <JoinOrg
              core={core}
              overview={overview}
              changed={changed}
              signIn={account.signIn}
            />
          ) : (
            <Page core={core} section={asked} account={account} />
          )}
        </div>
      </div>
    </div>
  );
}

function Page({
  core,
  section,
  account,
}: {
  core: Core;
  section: keyof typeof SECTIONS;
  account: Parameters<typeof Settings>[0]["account"];
}) {
  const t = useT();
  switch (section) {
    case "profile":
      return <Profile {...account} />;
    case "ai":
      return (
        <section
          aria-label={t("settings.ai")}
          className="mx-auto flex w-full max-w-190 flex-col gap-4 pt-2"
        >
          <h1 className="screen-title">{t("settings.ai")}</h1>
          <AiAccounts core={core} />
        </section>
      );
    case "notifications":
      return (
        <Notifications
          core={core}
          signedIn={account.signedIn !== false}
          signIn={account.signIn}
        />
      );
    case "look":
      return <Look signedIn={account.signedIn !== false} />;
    case "connectors":
      return (
        <div className="flex flex-col gap-8 [&>*+*]:border-t [&>*+*]:pt-6">
          <Connectors core={core} />
          <Secrets core={core} />
        </div>
      );
    case "groups":
      return (
        <div className="pt-2">
          <Groups core={core} />
        </div>
      );
    case "advanced":
      return (
        <section
          aria-label={t("settings.advanced")}
          className="flex max-w-2xl flex-col gap-8 pt-2 [&>*+*+*]:border-t [&>*+*+*]:pt-6"
        >
          <h1 className="screen-title">{t("settings.advanced")}</h1>
          <Automations core={core} />
          <WorkspaceDefault core={core} />
          <HubSettings core={core} />
          <Advanced core={core} />
        </section>
      );
  }
}
