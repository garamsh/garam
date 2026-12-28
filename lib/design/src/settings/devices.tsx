import {
  GlobeIcon,
  MonitorIcon,
  SmartphoneIcon,
  TerminalIcon,
} from "lucide-react";
import { type ReactNode, useState } from "react";

import { ConfirmDialog } from "./closing";
import { useEnv } from "./env";
import { SettingsButton, SettingsFailure } from "./frame";
import { PROFILE_BUTTON, ProfileBlock, ProfileLine } from "./profile-parts";

// How many devices stand before the rest are asked for.
const SHOWN_DEVICES = 5;

const MARKS = {
  browser: GlobeIcon,
  computer: MonitorIcon,
  phone: SmartphoneIcon,
  terminal: TerminalIcon,
} as const;

export interface Device {
  id: string;
  kind: keyof typeof MARKS;
  name: string;
  // When it signed in or was last used.
  detail?: ReactNode;
  // The device this screen is open on, which stands first.
  current?: boolean;
  // What is asked before it is signed out.
  askTitle: string;
  ask: string;
  // It rejects with the words the block shows.
  signOut: () => Promise<void>;
}

// The devices signed in to the account.
export function ProfileDevices({
  devices,
  signOutOthers,
}: {
  devices: readonly Device[];
  // Ends every sign-in but this one. Absent where the app cannot.
  signOutOthers?: () => Promise<void>;
}) {
  const { t } = useEnv();
  const [all, setAll] = useState(false);
  // The device asked about, or every other one.
  const [asking, setAsking] = useState<Device | "others">();
  const [pending, setPending] = useState(false);
  const [failure, setFailure] = useState<string>();
  const ordered = [...devices].sort(
    (one, other) => Number(!!other.current) - Number(!!one.current),
  );
  const shown = all ? ordered : ordered.slice(0, SHOWN_DEVICES);
  const rest = ordered.length - shown.length;
  const others = !!signOutOthers && devices.some((one) => !one.current);
  const signOut = () => {
    const act = asking === "others" ? signOutOthers : asking?.signOut;
    if (!act) return;
    setPending(true);
    setFailure(undefined);
    act()
      .catch((error: unknown) =>
        setFailure(error instanceof Error ? error.message : String(error)),
      )
      .finally(() => {
        setPending(false);
        setAsking(undefined);
      });
  };
  return (
    <ProfileBlock id="sign-out" title={t("prefs.devices")}>
      {shown.map((device) => {
        const Mark = MARKS[device.kind];
        const name = device.current ? t("prefs.device") : device.name;
        return (
          <ProfileLine
            key={device.id}
            mark={<Mark />}
            name={name}
            detail={device.detail}
          >
            <SettingsButton
              className={PROFILE_BUTTON}
              aria-label={`${t("prefs.signOut")}: ${device.name}`}
              onClick={() => setAsking(device)}
            >
              {t("prefs.signOut")}
            </SettingsButton>
          </ProfileLine>
        );
      })}
      {(rest > 0 || others) && (
        <li className="flex min-h-11 flex-wrap items-center justify-between gap-2 text-sm @2xl:pl-10">
          {rest > 0 ? (
            <button
              type="button"
              className="text-muted-foreground underline underline-offset-4"
              onClick={() => setAll(true)}
            >
              {t("prefs.moreDevices", { count: String(rest) })}
            </button>
          ) : (
            <span />
          )}
          {others && (
            <button
              type="button"
              className="text-muted-foreground underline underline-offset-4"
              onClick={() => setAsking("others")}
            >
              {t("prefs.signOutOthers")}
            </button>
          )}
        </li>
      )}
      {failure && (
        <li className="py-2 @2xl:pl-10">
          <SettingsFailure>{failure}</SettingsFailure>
        </li>
      )}
      {asking && (
        <ConfirmDialog
          title={
            asking === "others" ? t("prefs.signOutOthersAsk") : asking.askTitle
          }
          description={
            asking === "others" ? t("prefs.signOutOthersDetail") : asking.ask
          }
          confirm={t("prefs.signOut")}
          pending={pending}
          onConfirm={signOut}
          onClose={() => setAsking(undefined)}
        />
      )}
    </ProfileBlock>
  );
}
