import { Button } from "@garam/design/ui/button";
import { useEffect, useId, useState } from "react";

import { message } from "./message";
import type { Core } from "./place";
import {
  type DefaultChange,
  KIND_WORDS,
  type KindStatus,
  WorkspaceKind,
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
      setFailure(`Couldn’t read the default: ${message(error)}`);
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
        setFailure(`Couldn’t tell which bots would restart: ${message(error)}`);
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
      setFailure(`Couldn’t change the default: ${message(error)}`);
    } finally {
      setSaving(false);
    }
  };

  const restarts = change?.restarts?.length ?? 0;
  const pending = picked !== undefined && picked !== kept;
  return (
    <section className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">Where bots work</h1>
      <div className="flex flex-col gap-1">
        <label htmlFor={id} className="text-sm font-semibold">
          Default workspace
        </label>
        <select
          id={id}
          aria-describedby={hint}
          value={picked ?? kept ?? ""}
          disabled={kept === undefined || saving}
          onChange={(event) => choose(event.target.value as WorkspaceKind)}
          className="h-8 max-w-xs rounded-md border bg-background px-2 text-sm"
        >
          {Object.values(WorkspaceKind)
            .filter((kind) => kind !== WorkspaceKind.$zero)
            .map((kind) => {
              const status = kinds.find((one) => one.kind === kind);
              const lacks = status && !status.ready && kind !== kept;
              return (
                <option key={kind} value={kind} disabled={lacks}>
                  {lacks
                    ? `${KIND_WORDS[kind]} (this PC can’t run it${status.message ? `: ${status.message}` : ""})`
                    : KIND_WORDS[kind]}
                </option>
              );
            })}
        </select>
        <p id={hint} className="max-w-prose text-xs text-muted-foreground">
          Bots that don’t choose their own work here. A bot’s own choice is on
          its screen.
        </p>
      </div>
      {pending && change && (
        <div className="flex flex-col items-start gap-2" aria-live="polite">
          <p role="status" className="text-sm">
            {restarts === 0
              ? "No bot restarts for this."
              : restarts === 1
                ? "1 bot restarts for this, after its current task."
                : `${restarts} bots restart for this, each after its current task.`}
          </p>
          <div className="flex gap-2">
            <Button disabled={saving} onClick={() => void save(change.kind)}>
              {saving ? "Changing…" : "Change default"}
            </Button>
            <Button
              variant="outline"
              disabled={saving}
              onClick={() => {
                setPicked(undefined);
                setChange(undefined);
              }}
            >
              Cancel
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
