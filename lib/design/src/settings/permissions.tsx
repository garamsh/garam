import { ChevronRightIcon } from "lucide-react";
import { type ReactNode, useState } from "react";

import { cn } from "../lib/class-names";
import { useEnv } from "./env";
import {
  SettingsButton,
  SettingsEmpty,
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
  // True of a rule the platform keeps for something else, folded away.
  managed?: boolean;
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
  const row = (one: PermissionRow) => (
    <SettingsRow key={one.id} title={one.name} detail={one.detail}>
      <span className="text-sm text-muted-foreground">{one.value}</span>
    </SettingsRow>
  );
  const box = (rows: readonly PermissionRow[]) => {
    const managed = rows.filter((one) => one.managed);
    return (
      <SettingsGroup>
        {rows.filter((one) => !one.managed).map(row)}
        {managed.length > 0 && (
          <ManagedRules count={managed.length}>{managed.map(row)}</ManagedRules>
        )}
      </SettingsGroup>
    );
  };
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
          <SettingsEmpty>{t("prefs.noRules")}</SettingsEmpty>
        )}
        {!!rules?.length && box(rules)}
      </SettingsSection>
    </SettingsPage>
  );
}

// The rules sharing documents and folders wrote, one row that opens
// them, at the foot of the rules' box.
export function ManagedRules({
  count,
  children,
}: {
  count: number;
  // The rows, each as the box draws one.
  children: ReactNode;
}) {
  const { t } = useEnv();
  const [open, setOpen] = useState(false);
  return (
    <>
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="flex min-h-12 w-full cursor-pointer items-center gap-2 px-4 py-2 text-left text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
      >
        <span className="min-w-0">{t("prefs.managedRules")}</span>
        <span className="text-muted-foreground">{count}</span>
        <ChevronRightIcon
          aria-hidden
          className={cn(
            "ml-auto size-4 shrink-0 text-muted-foreground",
            open && "rotate-90",
          )}
        />
      </button>
      {open && children}
    </>
  );
}
