import { Button } from "@garam/design/ui/button";
import { useEffect, useId, useState } from "react";

import { useT } from "./i18n";
import { message } from "./message";
import type { Core } from "./place";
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
    <section className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">
        {t("workspace.where")}
      </h1>
      {offered.length < 2 ? (
        <p className="max-w-prose text-sm">{t("workspace.only")}</p>
      ) : (
        <div className="flex flex-col gap-1">
          <label htmlFor={id} className="text-sm font-semibold">
            {t("workspace.default")}
          </label>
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
          <p id={hint} className="max-w-prose text-xs text-muted-foreground">
            {t("workspace.defaultHint")}
          </p>
        </div>
      )}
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
    </section>
  );
}
