import { useEnv } from "./env";
import {
  SettingsButton,
  SettingsFailure,
  SettingsGroup,
  SettingsPage,
  SettingsRow,
  SettingsSection,
} from "./frame";

export interface PermissionRow {
  id: string;
  name: string;
  detail?: string;
  // What it comes to, or how it stands, in the app's words.
  value: string;
}

// What the person may do in the organization and the rules it is decided
// by. Both are read, never changed.
export function PermissionSettings({
  may,
  mayFailure,
  rules,
  rulesFailure,
  reload,
}: {
  // Absent until read.
  may?: readonly PermissionRow[];
  mayFailure?: string;
  rules?: readonly PermissionRow[];
  rulesFailure?: string;
  reload: () => void;
}) {
  const { t } = useEnv();
  const box = (rows: readonly PermissionRow[]) => (
    <SettingsGroup>
      {rows.map((one) => (
        <SettingsRow key={one.id} title={one.name} detail={one.detail}>
          <span className="text-sm text-muted-foreground">{one.value}</span>
        </SettingsRow>
      ))}
    </SettingsGroup>
  );
  return (
    <SettingsPage
      title={t("prefs.permissions")}
      action={
        <SettingsButton onClick={reload}>{t("prefs.reload")}</SettingsButton>
      }
    >
      <SettingsSection id="may-do" title={t("prefs.mayDo")}>
        {mayFailure && <SettingsFailure>{mayFailure}</SettingsFailure>}
        {may && box(may)}
      </SettingsSection>
      <SettingsSection id="rules" title={t("prefs.rules")}>
        {rulesFailure && <SettingsFailure>{rulesFailure}</SettingsFailure>}
        {rules?.length === 0 && (
          <p className="text-sm text-muted-foreground">{t("prefs.noRules")}</p>
        )}
        {!!rules?.length && box(rules)}
      </SettingsSection>
    </SettingsPage>
  );
}
