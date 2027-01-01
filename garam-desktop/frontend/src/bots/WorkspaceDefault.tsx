import { Button } from "@garam/design/ui/button";
import {
  SettingsGroup,
  SettingsRow,
  SettingsSection,
} from "@garam/design/settings/frame";
import { useEffect, useId, useState } from "react";

import { useT } from "../i18n";
import { message } from "../lib/message";
import { usePlatform } from "../lib/platform";
import type { Core } from "../core/place";
import {
  type DefaultChange,
  type KindStatus,
  WorkspaceKind,
  kindName,
  offeredKinds,
} from "./workspaceKind";

// Settings › This PC › Where bots work: the kind of workspace a bot
// has unless it chooses its own. Choosing another shows how many bots
// restart for it, each after its current task, before it is kept.
export function WorkspaceDefault({
  core,
}: {
  core: Pick<
    Core,
    | "workspaceKinds"
    | "workspaceDefault"
    | "previewWorkspaceDefault"
    | "setWorkspaceDefault"
  >;
}) {
  const t = useT();
  const { botsApart } = usePlatform();
  const [kept, setKept] = useState<WorkspaceKind>();
  const [kinds, setKinds] = useState<KindStatus[]>([]);
  const [picked, setPicked] = useState<WorkspaceKind>();
  const [change, setChange] = useState<DefaultChange>();
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<string>();
  const id = useId();
  const hint = useId();

  useEffect(() => {
    core.workspaceDefault().then(setKept, (error: unknown) => {
      setFailure(t("workspace.defaultUnreadable", { reason: message(error) }));
    });
    core.workspaceKinds().then(setKinds, () => setKinds([]));
  }, [core]);

  const choose = (kind: WorkspaceKind) => {
    setFailure(undefined);
    setPicked(kind);
    setChange(undefined);
    if (kind === kept) return;
    core.previewWorkspaceDefault(kind).then(
      (answer) => setChange(answer),
      (error: unknown) => {
        setPicked(undefined);
        setFailure(t("workspace.previewFailed", { reason: message(error) }));
      },
    );
  };
  const save = async (kind: WorkspaceKind) => {
    setSaving(true);
    setFailure(undefined);
    try {
      await core.setWorkspaceDefault(kind);
      setKept(kind);
      setPicked(undefined);
      setChange(undefined);
    } catch (error) {
      setFailure(t("workspace.defaultFailed", { reason: message(error) }));
    } finally {
      setSaving(false);
    }
  };

  const offered = offeredKinds(kinds);
  const restarts = change?.restarts?.length ?? 0;
  const pending = picked !== undefined && picked !== kept;
  return (
    <SettingsSection id="workspace" title={t("workspace.where")}>
      <SettingsGroup>
        {offered.length < 2 ? (
          <SettingsRow title={t(botsApart ? "linux.only" : "workspace.only")} />
        ) : (
          <SettingsRow
            title={<label htmlFor={id}>{t("workspace.default")}</label>}
            detail={<span id={hint}>{t("workspace.defaultHint")}</span>}
            wrap
          >
            <select
              id={id}
              aria-describedby={hint}
              value={picked ?? kept ?? ""}
              disabled={kept === undefined || saving}
              onChange={(event) => choose(event.target.value as WorkspaceKind)}
              className="h-8 max-w-xs rounded-md border bg-background px-2 text-sm"
            >
              {offered.map((kind) => {
                const status = kinds.find((one) => one.kind === kind);
                const lacks = status && !status.ready && kind !== kept;
                return (
                  <option key={kind} value={kind} disabled={lacks}>
                    {lacks
                      ? status.message
                        ? t("workspace.cannotRunWhy", {
                            kind: kindName(t, kind),
                            reason: status.message,
                          })
                        : t("workspace.cannotRun", { kind: kindName(t, kind) })
                      : kindName(t, kind)}
                  </option>
                );
              })}
            </select>
          </SettingsRow>
        )}
      </SettingsGroup>
      {pending && change && (
        <div className="flex flex-col items-start gap-2" aria-live="polite">
          <p role="status" className="text-sm">
            {restarts === 0
              ? t("workspace.restartsNone")
              : restarts === 1
                ? t("workspace.restartsOne")
                : t("workspace.restartsMany", { count: restarts })}
          </p>
          <div className="flex gap-2">
            <Button disabled={saving} onClick={() => void save(change.kind)}>
              {saving ? t("workspace.changing") : t("workspace.changeDefault")}
            </Button>
            <Button
              variant="outline"
              disabled={saving}
              onClick={() => {
                setPicked(undefined);
                setChange(undefined);
              }}
            >
              {t("workspace.cancel")}
            </Button>
          </div>
        </div>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </SettingsSection>
  );
}
