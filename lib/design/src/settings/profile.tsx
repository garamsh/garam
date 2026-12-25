import { type ReactNode, useState } from "react";

import { Rows } from "../components/rows-loading";
import { Button } from "../ui/button";
import { ClosingSection } from "./closing";
import { useEnv } from "./env";
import {
  SettingsButton,
  SettingsGroup,
  SettingsPage,
  SettingsRow,
} from "./frame";
import { NameRow } from "./name-row";

export type ProfileAccount =
  | {
      signedIn: false;
      signIn: () => void;
      // Why there is no sign-in any more, where the person ended it.
      notice?: string;
    }
  | {
      signedIn: true;
      name?: string;
      rename?: (name: string) => Promise<void>;
      // The organizations the person is in, by name.
      organizations?: readonly string[];
      signOut: () => void;
      // Ends this device's session and empties its keychain.
      disconnect?: () => void;
      // Opens where the account is deleted, which this screen does not
      // do itself. Where it rejects, its message is shown.
      deleteAccount?: () => Promise<void>;
    };

// Who is signed in, and the way out of it or in.
export function ProfileSettings({
  account,
  devices,
  closing,
}: {
  // Absent until the app knows.
  account?: ProfileAccount;
  // The devices signed in, where the app lists them.
  devices?: ReactNode;
  // Deleting the account, which stands last.
  closing?: ReactNode;
}) {
  const { t } = useEnv();
  // Disconnecting waits for the person to say yes.
  const [asking, setAsking] = useState(false);
  const [unopened, setUnopened] = useState<string>();
  const title = t("prefs.profile");
  if (!account) {
    return (
      <SettingsPage title={title}>
        <Rows label={t("prefs.reading")} rows={2} avatar={false} />
      </SettingsPage>
    );
  }
  if (!account.signedIn) {
    return (
      <SettingsPage title={title}>
        <SettingsGroup>
          <SettingsRow
            id="sign-in"
            title={t("prefs.signIn")}
            detail={
              account.notice && <span role="status">{account.notice}</span>
            }
            wrap
          >
            <Button onClick={account.signIn}>{t("prefs.signIn")}</Button>
          </SettingsRow>
        </SettingsGroup>
      </SettingsPage>
    );
  }
  const { disconnect, deleteAccount, organizations } = account;
  return (
    <SettingsPage title={title}>
      <SettingsGroup>
        <NameRow
          id="name"
          label={t("prefs.name")}
          name={account.name}
          rename={account.rename}
        />
        {organizations?.length ? (
          <SettingsRow
            id="organizations"
            title={t("prefs.organizations")}
            detail={organizations.join(", ")}
            wrap
          />
        ) : null}
      </SettingsGroup>
      {devices}
      <SettingsGroup>
        <SettingsRow id="sign-out" title={t("prefs.session")}>
          <SettingsButton onClick={account.signOut}>
            {t("prefs.signOut")}
          </SettingsButton>
        </SettingsRow>
        {disconnect && (
          <SettingsRow
            id="disconnect"
            title={t("prefs.device")}
            detail={asking ? t("prefs.disconnectAsk") : undefined}
            wrap
          >
            {asking ? (
              <div className="flex gap-2">
                <Button variant="ghost" onClick={() => setAsking(false)}>
                  {t("prefs.cancel")}
                </Button>
                <Button
                  variant="destructive"
                  onClick={() => {
                    setAsking(false);
                    disconnect();
                  }}
                  aria-label={t("prefs.disconnect")}
                >
                  {t("prefs.disconnectShort")}
                </Button>
              </div>
            ) : (
              <SettingsButton
                aria-label={t("prefs.disconnect")}
                onClick={() => setAsking(true)}
              >
                {t("prefs.disconnectShort")}
              </SettingsButton>
            )}
          </SettingsRow>
        )}
      </SettingsGroup>
      {deleteAccount && (
        <ClosingSection
          id="delete-account"
          title={t("prefs.deleteAccount")}
          name={account.name || t("prefs.deleteAccount")}
          detail={t("prefs.deleteAccountDetail")}
          action={t("prefs.deleteAccountShort")}
          actionLabel={t("prefs.deleteAccount")}
          failure={unopened}
          act={() => {
            setUnopened(undefined);
            deleteAccount().catch((error: unknown) =>
              setUnopened(
                error instanceof Error ? error.message : String(error),
              ),
            );
          }}
        />
      )}
      {closing}
    </SettingsPage>
  );
}
