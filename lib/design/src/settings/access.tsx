import { useEnv } from "./env";
import {
  SettingsButton,
  SettingsFailure,
  SettingsGroup,
  SettingsPage,
  SettingsRow,
  SettingsSection,
} from "./frame";

export interface AccessRow {
  id: string;
  // What was done, in the app's words.
  title: string;
  // Who did it and what came of it, as far as the app can say.
  detail?: string;
  // When, as the machine reads it and as the person does.
  at: string;
  when: string;
}

function Entries({ rows }: { rows: readonly AccessRow[] }) {
  return (
    <SettingsGroup>
      {rows.map((one) => (
        <SettingsRow
          key={one.id}
          title={<span className="font-normal">{one.title}</span>}
          detail={one.detail}
          wrap
        >
          <time dateTime={one.at} className="text-xs text-muted-foreground">
            {one.when}
          </time>
        </SettingsRow>
      ))}
    </SettingsGroup>
  );
}

// The openings of bots by their computers' owners, and the
// organization's records under them.
export function AccessSettings({
  openings,
  openingsFailure,
  records,
  recordsFailure,
  older,
  busy = false,
}: {
  // Absent until read.
  openings?: readonly AccessRow[];
  openingsFailure?: string;
  records?: readonly AccessRow[];
  recordsFailure?: string;
  // Present where there are records further back.
  older?: () => void;
  busy?: boolean;
}) {
  const { t } = useEnv();
  const none = (words: string) => (
    <p className="text-sm text-muted-foreground">{words}</p>
  );
  return (
    <SettingsPage title={t("prefs.access")}>
      <SettingsSection>
        <p className="text-sm text-muted-foreground">
          {t("prefs.accessAbout")}
        </p>
        {openingsFailure && (
          <SettingsFailure>{openingsFailure}</SettingsFailure>
        )}
        {openings?.length === 0 && none(t("prefs.noOpenings"))}
        {!!openings?.length && <Entries rows={openings} />}
      </SettingsSection>
      <SettingsSection id="audit-log" title={t("prefs.auditLog")}>
        {recordsFailure && <SettingsFailure>{recordsFailure}</SettingsFailure>}
        {records?.length === 0 && !older && none(t("prefs.noAudit"))}
        {!!records?.length && <Entries rows={records} />}
        {older && (
          <SettingsButton
            variant="ghost"
            className="self-start"
            disabled={busy}
            onClick={older}
          >
            {t("prefs.older")}
          </SettingsButton>
        )}
      </SettingsSection>
    </SettingsPage>
  );
}
