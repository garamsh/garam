import { Button } from "../ui/button";
import { useEnv } from "./env";
import {
  SettingsFailure,
  SettingsGroup,
  SettingsPage,
  SettingsRow,
  SettingsSwitch,
} from "./frame";

export interface NotificationKind {
  id: string;
  label: string;
  hint?: string;
  // Absent until it is read, and where the read failed.
  on?: boolean;
}

// Which notifications are raised. The rows stand whether or not the
// choice has been read.
export function NotificationSettings({
  kinds,
  busy = false,
  choose,
  failure,
  signIn,
}: {
  kinds: readonly NotificationKind[];
  // A change is on its way; another waits for its answer.
  busy?: boolean;
  choose: (id: string, on: boolean) => void;
  failure?: string;
  // Present where the choice is kept with an account and there is none.
  signIn?: () => void;
}) {
  const { t } = useEnv();
  return (
    <SettingsPage title={t("prefs.notifications")}>
      {signIn ? (
        <SettingsGroup>
          <SettingsRow title={t("prefs.signInFirst")}>
            <Button onClick={signIn}>{t("prefs.signIn")}</Button>
          </SettingsRow>
        </SettingsGroup>
      ) : (
        <div className="flex flex-col gap-3">
          <SettingsGroup>
            {kinds.map((kind) => (
              <SettingsRow
                key={kind.id}
                id={kind.id}
                title={kind.label}
                detail={kind.hint}
                wrap
              >
                <SettingsSwitch
                  label={kind.label}
                  checked={kind.on ?? false}
                  disabled={busy || kind.on === undefined}
                  onChange={(on) => choose(kind.id, on)}
                />
              </SettingsRow>
            ))}
          </SettingsGroup>
          {failure && <SettingsFailure>{failure}</SettingsFailure>}
        </div>
      )}
    </SettingsPage>
  );
}
