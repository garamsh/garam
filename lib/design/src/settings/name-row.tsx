import { useState } from "react";

import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { useEnv } from "./env";
import { SettingsRow } from "./frame";

// A name, changed where it stands.
export function NameRow({
  id,
  label,
  name,
  rename,
}: {
  id: string;
  label: string;
  // Absent where it could not be read.
  name?: string;
  // Absent where the person may not change it. It rejects with the
  // words the row shows.
  rename?: (name: string) => Promise<void>;
}) {
  const { t } = useEnv();
  // The name while it is being changed.
  const [draft, setDraft] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<string>();
  const save = () => {
    if (!rename || draft === undefined || saving || !draft.trim()) return;
    setSaving(true);
    setFailure(undefined);
    rename(draft).then(
      () => {
        setDraft(undefined);
        setSaving(false);
      },
      (error: unknown) => {
        setFailure(error instanceof Error ? error.message : String(error));
        setSaving(false);
      },
    );
  };
  return (
    <SettingsRow
      id={id}
      title={label}
      detail={
        failure ? (
          <span role="alert" className="text-danger">
            {failure}
          </span>
        ) : draft === undefined ? (
          (name ?? t("prefs.nameUnreadable"))
        ) : undefined
      }
      wrap={!!failure}
    >
      {draft !== undefined ? (
        <form
          className="flex w-full items-center gap-2"
          onSubmit={(event) => {
            event.preventDefault();
            save();
          }}
        >
          <Input
            autoFocus
            aria-label={label}
            value={draft}
            maxLength={100}
            onChange={(event) => setDraft(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Escape") setDraft(undefined);
            }}
          />
          <Button type="submit" disabled={saving || !draft.trim()}>
            {t("prefs.save")}
          </Button>
          <Button
            type="button"
            variant="ghost"
            onClick={() => {
              setDraft(undefined);
              setFailure(undefined);
            }}
          >
            {t("prefs.cancel")}
          </Button>
        </form>
      ) : (
        rename &&
        name !== undefined && (
          <Button variant="outline" onClick={() => setDraft(name)}>
            {t("prefs.change")}
          </Button>
        )
      )}
    </SettingsRow>
  );
}
