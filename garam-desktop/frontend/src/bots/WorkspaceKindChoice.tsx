import { useEffect, useId, useState } from "react";

import { useT } from "../i18n";
import type { Core } from "../core/place";
import {
  type KindStatus,
  WorkspaceKind,
  kindName,
  offeredKinds,
} from "./workspaceKind";

// Where a bot a registration makes will work, chosen among the kinds
// this PC can run (ADR-0253). An empty choice follows the PC's default.
// The organization is told how isolated that place is, so the choice is
// the person's to make when they offer or accept a bot.
export function WorkspaceKindChoice({
  core,
  value,
  change,
}: {
  core: Pick<Core, "workspaceKinds" | "workspaceDefault">;
  value: string;
  change: (kind: string) => void;
}) {
  const t = useT();
  const [kinds, setKinds] = useState<KindStatus[]>([]);
  const [fallback, setFallback] = useState(WorkspaceKind.KindHostSandbox);
  const id = useId();
  const hint = useId();

  useEffect(() => {
    core.workspaceDefault().then(setFallback, () => {});
    // Without what this PC can run, every kind is offered and the core
    // refuses one it cannot.
    core.workspaceKinds().then(setKinds, () => setKinds([]));
  }, [core]);

  const offered = offeredKinds(kinds);
  // Where one kind is all there is, the bot works there and there is
  // nothing to choose.
  if (offered.length < 2) return null;
  return (
    <div className="flex flex-col gap-1 text-sm">
      <label htmlFor={id}>{t("orgBots.workspace")}</label>
      <select
        id={id}
        aria-describedby={hint}
        value={value}
        onChange={(event) => change(event.target.value)}
        className="h-9 rounded-md border bg-background px-2 text-sm"
      >
        <option value="">
          {t("workspace.pcDefault", { kind: kindName(t, fallback) })}
        </option>
        {offered.map((kind) => {
          const status = kinds.find((one) => one.kind === kind);
          const lacks = status && !status.ready;
          return (
            <option key={kind} value={kind} disabled={lacks}>
              {lacks
                ? t("workspace.cannotRun", { kind: kindName(t, kind) })
                : kindName(t, kind)}
            </option>
          );
        })}
      </select>
      <span id={hint} className="text-xs text-muted-foreground">
        {t("orgBots.workspaceHint")}
      </span>
    </div>
  );
}
