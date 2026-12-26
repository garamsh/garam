import { useState } from "react";

import { useBusyHands } from "../hooks/use-handed";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { useEnv } from "./env";
import { SettingsButton, SettingsRow } from "./frame";
import { useUnsaved } from "./unsaved";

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
  const unsaved = draft !== undefined && draft !== name;
  useUnsaved(unsaved);
  useBusyHands(unsaved);
  const close = () => {
    setDraft(undefined);
    setFailure(undefined);
  };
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
              if (event.key === "Escape") close();
            }}
          />
          <Button type="submit" disabled={saving || !draft.trim()}>
            {t("prefs.save")}
          </Button>
          <Button type="button" variant="ghost" onClick={close}>
            {t("prefs.cancel")}
          </Button>
        </form>
      ) : (
        rename &&
        name !== undefined && (
          <SettingsButton onClick={() => setDraft(name)}>
            {t("prefs.change")}
          </SettingsButton>
        )
      )}
    </SettingsRow>
  );
}
