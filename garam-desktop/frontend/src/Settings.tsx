import { cn } from "@garam/design/lib/utils";

import { Advanced } from "./Advanced";
import type { Person } from "./account";
import { Automations } from "./Automations";
import { AiAccounts } from "./AiAccounts";
import { ClaudeLogin } from "./ClaudeLogin";
import { Connectors } from "./Connectors";
import { JoinOrg } from "./JoinOrg";
import { useT } from "./i18n";
import { Look } from "./Look";
import type { Word } from "./messages.en";
import { Notifications } from "./Notifications";
import type { Overview } from "./organization";
import { HubSettings } from "./HubSettings";
import type { Org } from "./OrgBadge";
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
  advanced: "settings.advanced",
} as const satisfies Record<string, Word>;

// A section, or "join": Advanced, opened on joining an organization.
export type SettingsSection = keyof typeof SECTIONS | "join";

// Settings: its sections at the left and the chosen one beside them.
export function Settings({
  core,
  section: asked,
  show,
  org,
  overview,
  changed,
  account,
}: {
  core: Core;
  section: SettingsSection;
  show: (section: SettingsSection) => void;
  org?: Org;
  overview?: Overview;
  // The signed-in person, as the app holds them.
  account: {
    signedIn?: boolean;
    person?: Person;
    signIn: () => void;
    signOut: () => void;
    rename: (name: string) => Promise<void>;
  };
  // Called once the core has changed the organizations.
  changed: () => void;
}) {
  const t = useT();
  const section = asked === "join" ? "advanced" : asked;
  return (
    <div className="flex items-start gap-6">
      <nav
        aria-label={t("settings.nav")}
        className="flex w-48 shrink-0 flex-col gap-0.5"
      >
        {(Object.keys(SECTIONS) as (keyof typeof SECTIONS)[]).map((one) => (
          <button
            key={one}
            type="button"
            aria-current={one === section ? "page" : undefined}
            onClick={() => show(one)}
            className={cn(
              "flex h-row-compact items-center rounded-md px-2 text-left text-sm hover:bg-accent",
              one === section && "bg-accent font-semibold",
            )}
          >
            {t(SECTIONS[one])}
          </button>
        ))}
      </nav>
      <div className="flex min-w-0 flex-1 flex-col gap-4">
        <Page
          core={core}
          section={section}
          // The organization's own screens are the shell's People and
          // Admin (ADR-0269); joining one is offered where the person
          // has none, or asked for it.
          joins={!org || asked === "join"}
          overview={overview}
          changed={changed}
          account={account}
        />
      </div>
    </div>
  );
}

function Page({
  core,
  section,
  joins,
  overview,
  changed,
  account,
}: {
  core: Core;
  section: keyof typeof SECTIONS;
  joins: boolean;
  overview?: Overview;
  changed: () => void;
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
          className="flex flex-col gap-4 pt-2"
        >
          <h1 className="text-2xl font-bold tracking-tight">
            {t("settings.ai")}
          </h1>
          <ClaudeLogin core={core} waiting={false} always />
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
    case "advanced":
      return (
        <section
          aria-label={t("settings.advanced")}
          className="flex max-w-2xl flex-col gap-8 pt-2 [&>*+*+*]:border-t [&>*+*+*]:pt-6"
        >
          <h1 className="text-2xl font-bold tracking-tight">
            {t("settings.advanced")}
          </h1>
          {joins && (
            <JoinOrg
              core={core}
              overview={overview}
              changed={changed}
              signIn={account.signIn}
            />
          )}
          <Automations core={core} />
          <WorkspaceDefault core={core} />
          <HubSettings core={core} />
          <Advanced core={core} />
        </section>
      );
  }
}
