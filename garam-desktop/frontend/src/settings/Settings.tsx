import { MenuEntry } from "@garam/design/menu/entry";
import { MenuProvider } from "@garam/design/menu/env";
import { AppWindowIcon, CircleHelpIcon } from "lucide-react";
import { SettingsPage, useShownRow } from "@garam/design/settings/frame";
import { RemoteDevices } from "@garam/design/settings/remote-devices";
import { SettingsEntries, SettingsFind } from "@garam/design/settings/menu";
import { findRows } from "@garam/design/settings/rows";
import {
  SECTION_WORDS,
  type SettingsKey,
} from "@garam/design/settings/sections";
import { useHeld, useHeldScroll } from "@garam/design/hooks/use-held";
import {
  type ReactNode,
  Fragment,
  useCallback,
  useContext,
  useMemo,
  useState,
} from "react";

import { ScreenBoundary } from "../components/ScreenBoundary";
import { Advanced } from "../computer/Advanced";
import type { Person } from "../core/account";
import { Automations } from "../bots/Automations";
import { AiAccounts } from "../auth/AiAccounts";
import { type ConsoleScreen, isConsoleScreen } from "./consoleScreens";
import { Connectors } from "./Connectors";
import { SlackLinks } from "./SlackLinks";
import { Groups } from "../orgs/Groups";
import { HubSettings } from "./HubSettings";
import { JoinOrg } from "../orgs/JoinOrg";
import { message } from "../lib/message";
import { translate, useFormat, useT } from "../i18n";
import { HelpOpener } from "../lib/help";
import { useBotsHere } from "../lib/platform";
import { useHasLinux } from "../linux/useLinux";
import { Wipe } from "../linux/Wipe";
import { InColumn } from "../menu/ListColumn";
import { InSettings } from "./InSettings";
import { Look } from "./Look";
import { Notifications } from "./Notifications";
import { OProducts } from "../store/OProducts";
import { type Joined, type Overview } from "../core/organization";
import { type Core } from "../core/place";
import { Profile } from "../auth/Profile";
import { Secrets } from "./Secrets";
import { useRemoteOffered } from "../lib/useRemoteOffered";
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

// Every screen Settings offers with the organization chosen: the
// person's own, and the organization's products. The rest of an
// organization's screens are the console's.
export function settingsScreens(
  org: Joined | undefined,
  remote = false,
  botsHere = true,
) {
  // Before "computer", where the menu has it.
  const all: SettingsKey[] = remote
    ? [...MINE_SCREENS.slice(0, -1), "devices", "computer"]
    : MINE_SCREENS;
  const mine = botsHere ? all : all.filter((one) => !OF_BOTS.has(one));
  return org ? [...mine, "products" as const] : mine;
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
  console = [],
  openConsole,
  openConsoleHome,
  finding,
  setFinding,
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
    unreached?: boolean;
    rename: (name: string) => Promise<void>;
    openAccount: () => Promise<void>;
  };
  // Called once the core has changed the organizations.
  changed: () => void;
  // The chosen organization, where there is one.
  org?: Joined;
  // The organization's screens in the console that looking through the
  // settings leads to, and how one is opened.
  console?: readonly ConsoleScreen[];
  openConsole?: (screen: ConsoleScreen) => void;
  // Opens the organization's console from the settings' own menu, which
  // the new frame leaves as the one way in.
  openConsoleHome?: () => void;
  finding: boolean;
  setFinding: (finding: boolean) => void;
  // A line another screen leads to, told of once it is on the screen.
  sought?: string;
  reached?: () => void;
}) {
  const t = useT();
  const openHelp = useContext(HelpOpener);
  const env = useMemo(() => ({ t }), [t]);
  const remote = useRemoteOffered(core.remote);
  const botsHere = useBotsHere();
  const screens = settingsScreens(org, remote, botsHere);
  // A screen the organization chosen does not offer gives way.
  const shown: SettingsSection =
    asked === "join" || screens.includes(asked) ? asked : "profile";
  const scrolled = useHeldScroll({ org: "", screen: "settings", id: shown });
  // The row looked for, until it is on the screen.
  const [row, setRow] = useState<string>();
  const found = useCallback(() => {
    setRow(undefined);
    reached?.();
  }, [reached]);
  const page = useShownRow(row ?? sought, found);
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
      // Leaving is on the organization's people, under Teams.
      case "leave-organization":
        return false;
      case "name":
      case "sign-out":
      case "chats":
      case "faults":
        return signedIn;
      case "organizations":
        return !!account.person?.orgs?.length;
      case "delete-account":
        return signedIn;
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
            to={(key) => ({ onSelect: () => press(key) })}
          />
          {/* The help page is no screen of Settings, so it stands apart. */}
          <ul className="pt-4 pb-2">
            {openConsoleHome && (
              <MenuEntry
                icon={AppWindowIcon}
                label={t("shell.console")}
                outward
                onSelect={openConsoleHome}
              />
            )}
            <MenuEntry
              icon={CircleHelpIcon}
              label={t("help.menu")}
              outward
              onSelect={() => openHelp()}
            />
          </ul>
        </MenuProvider>
      </InColumn>
      <SettingsFind
        open={finding}
        onOpenChange={setFinding}
        screens={[...screens, ...console]}
        rows={rows}
        pick={(screen, to) => {
          if (isConsoleScreen(screen)) return openConsole?.(screen);
          show(screen);
          setRow(to);
        }}
        more={[
          {
            label: t("help.menu"),
            words: [
              ...translate("en", "help.keywords").split(" "),
              ...translate("ko", "help.keywords").split(" "),
            ],
            run: () => openHelp(),
          },
        ]}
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
              ) : org && shown === "products" ? (
                <OProducts key={org.id} core={core} org={org.id} />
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
  const hasLinux = useHasLinux();
  switch (section) {
    case "profile":
      return <Profile core={core} {...account} />;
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
          <Connectors core={core}>
            {account.signedIn !== false && account.person && (
              <SlackLinks core={core} person={account.person} />
            )}
          </Connectors>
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
          {hasLinux && core.linux && <Wipe port={core.linux} />}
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
