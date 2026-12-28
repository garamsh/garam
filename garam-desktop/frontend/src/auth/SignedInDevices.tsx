import { type Device, ProfileDevices } from "@garam/design/settings/devices";

import type { Session } from "../core/account";
import { useFormat, useT } from "../i18n";
import { message } from "../lib/message";

// The person's sign-ins as the profile's devices, each signed out alone.
export function SignedInDevices({
  sessions,
  signOut,
  revoke,
  changed,
  remote,
}: {
  sessions: readonly Session[];
  // Signs this app out.
  signOut: () => void;
  revoke: (id: string) => Promise<void>;
  // Called once a sign-in was ended, or one could not be.
  changed: () => void;
  // This build has remote use, whose keys a sign-out here deletes.
  remote: boolean;
}) {
  const t = useT();
  const format = useFormat();
  const day = (at: string) =>
    format.date(at, { month: "long", day: "numeric" });
  const end = async (id: string) => {
    try {
      await revoke(id);
    } catch (error) {
      throw new Error(message(error, t));
    } finally {
      changed();
    }
  };
  // Each is tried, whatever became of the one before.
  const endAll = async (ids: string[]) => {
    const failed: unknown[] = [];
    for (const id of ids) {
      await revoke(id).catch((error: unknown) => failed.push(error));
    }
    changed();
    if (failed.length > 0) {
      throw new Error(
        t("profile.devices.othersFailed", {
          count: String(failed.length),
          reason: message(failed[0], t),
        }),
      );
    }
  };
  const devices: Device[] = sessions.map((session) => {
    const name = session.browser
      ? t("profile.devices.browser")
      : session.name || t("profile.devices.app");
    return {
      id: session.id,
      kind: session.browser ? "browser" : "computer",
      name,
      current: session.current,
      // This one's line is headed "this device", so it says which.
      detail: session.current
        ? name
        : session.usedAt
          ? t("profile.devices.usedOn", { date: day(session.usedAt) })
          : t("profile.devices.signedInOn", { date: day(session.createdAt) }),
      askTitle: t("profile.devices.askTitle", { name }),
      ask: !session.current
        ? t("profile.devices.askElsewhere")
        : remote
          ? `${t("profile.devices.askHere")} ${t("profile.devices.askHereRemote")}`
          : t("profile.devices.askHere"),
      signOut: session.current ? async () => signOut() : () => end(session.id),
    };
  });
  const others = sessions.filter((session) => !session.current);
  return (
    <ProfileDevices
      devices={devices}
      signOutOthers={() => endAll(others.map((session) => session.id))}
    />
  );
}
