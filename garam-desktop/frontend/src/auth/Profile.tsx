import { SettingsFailure } from "@garam/design/settings/frame";
import { ProfileSettings } from "@garam/design/settings/profile";
import { useCallback, useEffect } from "react";

import type { Person } from "../core/account";
import type { Core } from "../core/place";
import { useT } from "../i18n";
import { InSettings } from "../settings/InSettings";
import { useRemoteOffered } from "../lib/useRemoteOffered";
import { message } from "../lib/message";
import { useRead } from "../lib/useRead";
import { SignedInDevices } from "./SignedInDevices";
import { SignInWays } from "./SignInWays";

// The account's reads say so where the PC holds no sign-in any more, which
// the page hears before the app's own question about it is answered.
const signedOutCode = "account.signed_out";

// Who is signed in, and the way out of it or in.
export function Profile({
  core,
  signedIn: said,
  person,
  signIn,
  signOut,
  unreached,
  rename,
  openAccount,
}: {
  core: Core;
  // Absent until the core answers.
  signedIn?: boolean;
  // Absent until the core answers, or where it could not read it.
  person?: Person;
  signIn: () => void;
  signOut: () => void;
  // Just signed out without garam being reached.
  unreached?: boolean;
  // Changes the person's name.
  rename?: (name: string) => Promise<void>;
  // Opens the person's page of garam.sh in the browser, where the ways
  // to sign in are changed and the account is deleted.
  openAccount: () => Promise<void>;
}) {
  const t = useT();
  const account = said ? person?.id : undefined;
  const remote = useRemoteOffered(core.remote);
  const ways = useRead(
    useCallback(
      async () => (account ? await core.signInWays() : undefined),
      [core, account],
    ),
    { org: "", screen: "profile", id: "ways" },
  );
  const sessions = useRead(
    useCallback(
      async () => (account ? await core.sessions() : undefined),
      [core, account],
    ),
    { org: "", screen: "profile", id: "sessions" },
  );
  // What was changed on garam.sh is read on coming back from there.
  const { refresh: readWays } = ways;
  const { refresh: readSessions } = sessions;
  useEffect(() => {
    const read = () => {
      readWays();
      readSessions();
    };
    window.addEventListener("focus", read);
    return () => window.removeEventListener("focus", read);
  }, [readWays, readSessions]);
  const lost = [ways.code, sessions.code].includes(signedOutCode);
  const signedIn = said && !lost;
  return (
    <InSettings>
      <ProfileSettings
        account={
          signedIn === undefined
            ? undefined
            : !signedIn
              ? {
                  signedIn: false,
                  signIn,
                  notice: lost
                    ? t("signIn.ended")
                    : unreached
                      ? t("profile.disconnectedUnreached")
                      : undefined,
                }
              : {
                  signedIn: true,
                  name: person?.name,
                  rename:
                    person && rename
                      ? (name) =>
                          rename(name).catch((error: unknown) => {
                            throw new Error(
                              t("profile.renameFailed", {
                                reason: message(error),
                              }),
                            );
                          })
                      : undefined,
                  organizations: person?.orgs ?? undefined,
                  signOut,
                  deleteAccount: openAccount,
                }
        }
        ways={
          account &&
          signedIn && (
            <>
              {ways.data && (
                <SignInWays ways={ways.data} openAccount={openAccount} />
              )}
              {ways.failure && (
                <SettingsFailure>
                  {t("profile.ways.readFailed", { reason: ways.failure })}
                </SettingsFailure>
              )}
              {sessions.failure && (
                <SettingsFailure>
                  {t("profile.devices.readFailed", {
                    reason: sessions.failure,
                  })}
                </SettingsFailure>
              )}
            </>
          )
        }
        // Without a list that holds this app, the screen's own sign-out stays.
        devices={
          account &&
          signedIn &&
          !sessions.failure &&
          sessions.data?.some((session) => session.current) ? (
            <SignedInDevices
              sessions={sessions.data}
              signOut={signOut}
              revoke={core.revokeSession}
              changed={readSessions}
              remote={!!remote}
            />
          ) : undefined
        }
      />
    </InSettings>
  );
}
