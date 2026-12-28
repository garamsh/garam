import { MenuProvider } from "@garam/design/menu/env";
import { Rows } from "@garam/design/components/rows-loading";
import {
  SettingsButton,
  SettingsFailure,
  SettingsPage,
  useShownRow,
} from "@garam/design/settings/frame";
import { RemoteDevices } from "@garam/design/settings/remote-devices";
import { SettingsEntries, SettingsFind } from "@garam/design/settings/menu";
import { findRows } from "@garam/design/settings/rows";
import {
  ofOrganization,
  SECTION_WORDS,
  type SettingsKey,
} from "@garam/design/settings/sections";
import { SkillsProvider } from "@garam/design/skills/env";
import { SkillsSettings } from "@garam/design/skills/screen";
import { useHeld, useHeldScroll } from "@garam/design/hooks/use-held";
import {
  type ReactNode,
  Fragment,
  useCallback,
  useEffect,
  useMemo,
  useState,
} from "react";

import { useReturnable } from "../menu/places";
import { ScreenBoundary } from "../components/ScreenBoundary";
import { Advanced } from "../computer/Advanced";
import type { Person } from "../core/account";
import { Automations } from "../bots/Automations";
import { AiAccounts } from "../auth/AiAccounts";
import { Computers } from "../orgs/Computers";
import { Connectors } from "./Connectors";
import { Groups } from "../orgs/Groups";
import { HubSettings } from "./HubSettings";
import { JoinOrg } from "../orgs/JoinOrg";
import { message } from "../lib/message";
import { useFormat, useT } from "../i18n";
import { useBotsHere } from "../lib/platform";
import { InColumn } from "../menu/ListColumn";
import { InSettings } from "./InSettings";
import { Look } from "./Look";
import { Members } from "../orgs/Members";
import { Notifications } from "./Notifications";
import { OProducts } from "../store/OProducts";
import { OrgAccess } from "../orgs/OrgAccess";
import { OrgGeneral } from "../orgs/OrgGeneral";
import { InviteMember, OrgInvitations } from "../orgs/OrgInvitations";
import { administers, type Joined, type Overview } from "../core/organization";
import { Permissions } from "../orgs/Permissions";
import { type Core, ListingState } from "../core/place";
import { Profile } from "../auth/Profile";
import { Secrets } from "./Secrets";
import { skillsPort, useSkills, useSkillsEnv } from "../skills/skillsPort";
import { useRead } from "../lib/useRead";
import { WorkspaceDefault } from "../bots/WorkspaceDefault";

// A screen of Settings, or "join": joining or making an organization,
// which the menu's + opens.
export type SettingsSection = SettingsKey | "join";

const MINE_SCREENS: SettingsKey[] = [
  "profile",
  "ai",
  "notifications",
  "look",
  "connectors",
  "automations",
  "computer",
];

// The screens that are all about this PC's bots, and the rows of the
// others that are: a computer that runs no bot offers neither.
const OF_BOTS = new Set<SettingsKey>(["ai", "connectors", "automations"]);
const ROWS_OF_BOTS = new Set<string>([
  "services",
  "secrets",
  "daemon",
  "developer",
  "workspace",
  "stop-switch",
  "automations",
  "limits",
  "groups",
]);

// Whether the core has remote use, which only a build made with it
// says: the call is refused elsewhere.
export function useRemoteBuilt(core: Core) {
  const [built, setBuilt] = useState(false);
  useEffect(() => {
    void core.remote?.built().then(setBuilt, () => setBuilt(false));
  }, [core]);
  return built;
}

// The organization's screens for the person's role in it: none while the
// role is being read, so the menu never loses one, and its products alone
// for a member. A role that could not be read hides none, since the
// organization refuses what the person may not do. Skills is offered to
// whom the organization says may apply them (ADR-0429), whatever their
// role.
export function organizationScreens(
  role: { role: string; failure?: string } | undefined,
  mayApplySkills = false,
): SettingsKey[] {
  if (!role) return [];
  const skills: SettingsKey[] = mayApplySkills ? ["skills"] : [];
  if (!role.failure && !administers(role.role)) return ["products", ...skills];
  return [
    "general",
    "products",
    "members",
    "permissions",
    "access",
    ...skills,
    "org-connectors",
  ];
}

// Every screen Settings offers with the organization chosen.
export function settingsScreens(
  org: Joined | undefined,
  role: { role: string; failure?: string } | undefined,
  mayApplySkills?: boolean,
  remote = false,
  botsHere = true,
) {
  // Before "computer", where the menu has it.
  const all: SettingsKey[] = remote
    ? [...MINE_SCREENS.slice(0, -1), "devices", "computer"]
    : MINE_SCREENS;
  const mine = botsHere ? all : all.filter((one) => !OF_BOTS.has(one));
  return org ? [...mine, ...organizationScreens(role, mayApplySkills)] : mine;
}

// Settings: its menu in the column and the chosen screen beside it.
export function Settings({
  core,
  section: asked,
  show,
  overview,
  changed,
  account,
  org,
  role,
  retry,
  finding,
  setFinding,
  openPage,
  sought,
  reached,
  openChat,
  newBot,
  leave = (act) => act(),
}: {
  core: Core;
  // Runs a move once what is unsent may be left.
  leave?: (act: () => void) => void;
  // Opens the chat with a bot, and the card a bot is made with.
  openChat?: (bot: string) => void;
  newBot?: () => void;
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
  // The chosen organization, where there is one, and the person's role
  // in it once read.
  org?: Joined;
  role?: { role: string; failure?: string };
  // Reads the role again.
  retry: () => void;
  finding: boolean;
  setFinding: (finding: boolean) => void;
  // Opens a page in the organization's Cowork.
  openPage: (org: string, page: string) => void;
  // A line another screen leads to, told of once it is on the screen.
  sought?: string;
  reached?: () => void;
}) {
  const t = useT();
  const env = useMemo(() => ({ t }), [t]);
  const skills = useSkills(core.skills, account.person?.id, org?.id);
  const remote = useRemoteBuilt(core);
  const botsHere = useBotsHere();
  const screens = settingsScreens(
    org,
    role,
    skills.data?.mayApply,
    remote,
    botsHere,
  );
  // A screen the organization chosen does not offer gives way. One of
  // the organization's waits for the role rather than giving way, and
  // Skills for what the organization says of them.
  const waiting =
    !!org &&
    asked !== "join" &&
    ofOrganization(asked) &&
    (!role || (asked === "skills" && skills.reading));
  const shown: SettingsSection =
    asked === "join" || waiting || screens.includes(asked)
      ? asked
      : org
        ? "products"
        : "profile";
  const scrolled = useHeldScroll({ org: "", screen: "settings", id: shown });
  // The row looked for, until it is on the screen.
  const [row, setRow] = useState<string>();
  const found = useCallback(() => {
    setRow(undefined);
    reached?.();
  }, [reached]);
  const page = useShownRow(row ?? sought, found);
  // Developer mode is a row only where the bot service answers.
  const [developer, setDeveloper] = useState(false);
  useEffect(() => {
    if (!finding || !botsHere) return;
    void core
      .daemonStatus()
      .then((s) => setDeveloper(s.state === ListingState.ListingRead));
  }, [core, finding, botsHere]);
  // The menu's press on the screen already shown leads back from what
  // was opened on it: the screen is drawn anew, and the automation left
  // open, which is held past that, is closed.
  const [again, setAgain] = useState(0);
  const [, , closeAutomation] = useHeld<string | undefined>(
    { org: "", screen: "automations" },
    undefined,
  );
  const press = (key: SettingsKey) => {
    if (key !== shown) return show(key);
    leave(() => {
      closeAutomation();
      setAgain((n) => n + 1);
    });
  };
  const signedIn = account.signedIn !== false;
  const rows = findRows(t, (one) => {
    if (!botsHere && ROWS_OF_BOTS.has(one)) return false;
    switch (one) {
      // Only the web offers it.
      case "errands":
        return false;
      case "name":
      case "sign-out":
      case "chats":
      case "faults":
        return signedIn;
      case "organizations":
        return !!account.person?.orgs?.length;
      case "disconnect":
        return signedIn && !!account.disconnect;
      case "delete-account":
        return signedIn && !!account.deleteAccount;
      case "developer":
        return developer;
      default:
        return true;
    }
  });
  return (
    <InSettings>
      <InColumn>
        <MenuProvider env={env}>
          <SettingsEntries
            screens={screens}
            current={shown === "join" ? undefined : shown}
            reading={!!org && !role}
            to={(key) => ({ onSelect: () => press(key) })}
          />
        </MenuProvider>
      </InColumn>
      <SettingsFind
        open={finding}
        onOpenChange={setFinding}
        screens={screens}
        rows={rows}
        pick={(screen, to) => {
          show(screen);
          setRow(to);
        }}
      />
      <div
        ref={scrolled}
        className="min-h-0 flex-1 overflow-y-auto px-4 pt-10 pb-10 md:px-10"
      >
        <div
          ref={page}
          className="mx-auto flex w-full max-w-220 flex-col gap-4 has-[[data-wide]]:max-w-none"
        >
          <Fragment key={again}>
            <ScreenBoundary screen={`settings/${shown}`} of={org?.id}>
              {shown === "join" ? (
                // Joining is a page of its own, opened by the menu's +.
                <JoinOrg
                  core={core}
                  overview={overview}
                  changed={changed}
                  signIn={account.signIn}
                />
              ) : org && ofOrganization(shown) ? (
                <>
                  {role?.failure && (
                    <div className="flex flex-wrap items-center gap-3">
                      <SettingsFailure>
                        {t("admin.roleFailed", { reason: role.failure })}
                      </SettingsFailure>
                      <SettingsButton onClick={retry}>
                        {t("prefs.retry")}
                      </SettingsButton>
                    </div>
                  )}
                  {shown === "skills" ? (
                    screens.includes(shown) && account.person ? (
                      <OrgSkills
                        key={org.id}
                        core={core}
                        account={account.person.id}
                        org={org.id}
                        openPage={openPage}
                      />
                    ) : (
                      <SettingsPage title={t(SECTION_WORDS.skills)}>
                        <Rows label={t("shell.checking")} />
                      </SettingsPage>
                    )
                  ) : role || shown === "products" ? (
                    <OrganizationPage
                      key={org.id}
                      core={core}
                      org={org}
                      role={role?.role ?? ""}
                      section={shown}
                      changed={changed}
                    />
                  ) : (
                    <SettingsPage title={t(SECTION_WORDS[shown])}>
                      <Rows label={t("shell.checking")} />
                    </SettingsPage>
                  )}
                </>
              ) : (
                <Page
                  core={core}
                  section={shown}
                  account={account}
                  openChat={openChat}
                  newBot={newBot}
                />
              )}
            </ScreenBoundary>
          </Fragment>
        </div>
      </div>
    </InSettings>
  );
}

function Page({
  core,
  section,
  account,
  openChat,
  newBot,
}: {
  openChat?: (bot: string) => void;
  newBot?: () => void;
  core: Core;
  section: SettingsKey;
  account: Parameters<typeof Settings>[0]["account"];
}) {
  const t = useT();
  const botsHere = useBotsHere();
  switch (section) {
    case "profile":
      return <Profile {...account} />;
    case "ai":
      return (
        <SettingsPage title={t(SECTION_WORDS.ai)}>
          <AiAccounts core={core} />
        </SettingsPage>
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
        <SettingsPage title={t(SECTION_WORDS.connectors)}>
          <Connectors core={core} />
          <Secrets core={core} />
        </SettingsPage>
      );
    case "automations":
      return <Automations core={core} openChat={openChat} newBot={newBot} />;
    case "devices":
      return <Devices core={core} />;
    case "computer":
      return (
        <SettingsPage title={t(SECTION_WORDS.computer)}>
          <Advanced core={core} />
          {botsHere && (
            <>
              <WorkspaceDefault core={core} />
              <HubSettings core={core} />
              <Groups core={core} />
            </>
          )}
        </SettingsPage>
      );
    default:
      return null;
  }
}

// The mark over a dialog that covers the window, which leads nowhere
// here.
function Mark({
  className,
  children,
}: {
  className?: string;
  children: ReactNode;
}) {
  return <span className={className}>{children}</span>;
}

function Devices({ core }: { core: Core }) {
  const t = useT();
  const format = useFormat();
  if (!core.remote) return null;
  return (
    <RemoteDevices
      port={core.remote}
      t={t}
      title={t(SECTION_WORDS.devices)}
      message={(error) => message(error, t)}
      problem={(code) => message(new Error(code, { cause: { code } }), t)}
      formatDate={(at) => format.date(at, { month: "long", day: "numeric" })}
      link={Mark}
    />
  );
}

function OrganizationPage({
  core,
  org,
  role,
  section,
  changed,
}: {
  core: Core;
  org: Joined;
  role: string;
  section: SettingsKey;
  changed: () => void;
}) {
  switch (section) {
    case "general":
      return <OrgGeneral core={core} org={org} changed={changed} />;
    case "products":
      return <OProducts core={core} org={org.id} />;
    case "members":
      return <MembersPage core={core} org={org.id} role={role} />;
    case "permissions":
      return <Permissions key={org.id} core={core} org={org.id} />;
    case "access":
      return <AccessPage core={core} org={org.id} />;
    case "org-connectors":
      return <Computers core={core} org={org.id} />;
    default:
      return null;
  }
}

function MembersPage({
  core,
  org,
  role,
}: {
  core: Core;
  org: string;
  role: string;
}) {
  // Counts the invitations made here, so the list of them is read again.
  const [invited, setInvited] = useState(0);
  return (
    <Members
      core={core}
      org={org}
      role={role}
      action={
        <InviteMember
          core={core}
          org={org}
          made={() => setInvited((n) => n + 1)}
        />
      }
      invitations={<OrgInvitations key={invited} core={core} org={org} />}
    />
  );
}

function OrgSkills({
  core,
  account,
  org,
  openPage,
}: {
  core: Core;
  account: string;
  org: string;
  openPage: (org: string, page: string) => void;
}) {
  const env = useSkillsEnv();
  const port = useMemo(
    () => core.skills && skillsPort(core.skills, account),
    [core, account],
  );
  const [open, setOpen] = useState<string>();
  useReturnable("settings.skill", open, setOpen);
  if (!port) return null;
  return (
    <SkillsProvider env={env}>
      <SkillsSettings
        port={port}
        org={org}
        open={open}
        show={setOpen}
        openPage={(skill) => openPage(org, skill)}
      />
    </SkillsProvider>
  );
}

function AccessPage({ core, org }: { core: Core; org: string }) {
  const opened = useRead(useCallback(() => core.botAccess(org), [core, org]));
  return <OrgAccess core={core} org={org} opened={opened} />;
}
