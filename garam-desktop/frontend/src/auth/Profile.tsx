import { ProfileSettings } from "@garam/design/settings/profile";

import type { Person } from "../core/account";
import { useT } from "../i18n";
import { InSettings } from "../settings/InSettings";
import { message } from "../lib/message";

// Who is signed in, and the way out of it or in.
export function Profile({
  signedIn,
  person,
  signIn,
  signOut,
  disconnect,
  disconnected,
  rename,
  deleteAccount,
}: {
  // Absent until the core answers.
  signedIn?: boolean;
  // Absent until the core answers, or where it could not read it.
  person?: Person;
  signIn: () => void;
  signOut: () => void;
  // Ends this device's session, and empties its keychain.
  disconnect?: () => void;
  // This device was just disconnected: garam ended the session, or was
  // not reached.
  disconnected?: "revoked" | "unreached";
  // Changes the person's name.
  rename?: (name: string) => Promise<void>;
  // Opens garam.sh in the browser, where the account is deleted.
  deleteAccount?: () => Promise<void>;
}) {
  const t = useT();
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
                  notice:
                    disconnected &&
                    t(
                      disconnected === "revoked"
                        ? "profile.disconnected"
                        : "profile.disconnectedUnreached",
                    ),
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
                  organizations: person?.orgs?.map((org) => org.name),
                  signOut,
                  disconnect,
                  deleteAccount,
                }
        }
      />
    </InSettings>
  );
}
