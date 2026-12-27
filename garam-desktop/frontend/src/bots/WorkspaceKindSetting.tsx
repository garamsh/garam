import { useEffect, useId, useState } from "react";

import { AskDialog } from "./AskDialog";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Bot, Core } from "../core/place";
import {
  type KindStatus,
  WorkspaceKind,
  kindName,
  offeredKinds,
} from "./workspaceKind";

// What the choice that follows the PC's default says.
const FOLLOW = "follow";

// Where a bot's work runs, and the choice of another kind, or of the
// PC's default, among those this PC can run. A change restarts the bot
// after its current task, so it is asked about first.
export function WorkspaceKindSetting({
  core,
  bot,
  now,
  changed,
}: {
  core: Pick<
    Core,
    "participants" | "workspaceKinds" | "workspaceDefault" | "setWorkspaceKind"
  >;
  bot: Bot;
  now: number;
  // The bot was changed: the list is read again.
  changed: () => void;
}) {
  const t = useT();
  const { name } = bot;
  // Absent until the hub answers, and where the hub holds no such bot.
  const [own, setOwn] = useState<WorkspaceKind>();
  const [held, setHeld] = useState(false);
  const [fallback, setFallback] = useState(WorkspaceKind.KindHostSandbox);
  const [kinds, setKinds] = useState<KindStatus[]>([]);
  const [unread, setUnread] = useState<string>();
  // The choice made and not yet confirmed.
  const [picked, setPicked] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<string>();
  const id = useId();
  const hint = useId();

  useEffect(() => {
    core.participants().then(
      (all) => {
        const one = all.find((p) => p.id === name);
        setHeld(one !== undefined);
        setOwn(one?.workspaceKind ?? WorkspaceKind.$zero);
      },
      (error: unknown) => setUnread(message(error)),
    );
    core.workspaceDefault().then(setFallback, () => {});
    // Without what this PC can run, every kind is offered and the
    // core refuses one it cannot.
    core.workspaceKinds().then(setKinds, () => setKinds([]));
  }, [core, name]);

  const save = async (choice: string) => {
    setSaving(true);
    setFailure(undefined);
    try {
      await core.setWorkspaceKind(
        name,
        choice === FOLLOW ? WorkspaceKind.$zero : (choice as WorkspaceKind),
      );
      setOwn(
        choice === FOLLOW ? WorkspaceKind.$zero : (choice as WorkspaceKind),
      );
      setPicked(undefined);
      changed();
    } catch (error) {
      setFailure(t("workspace.changeFailed", { reason: message(error) }));
    } finally {
      setSaving(false);
    }
  };

  const offered = offeredKinds(kinds);
  // Where one kind is all there is, the bot works there and there is
  // nothing to choose.
  if (offered.length < 2) return null;
  if (!held || own === undefined) {
    return unread ? (
      <p role="alert" className="text-xs text-danger">
        {t("workspace.unreadable", { reason: unread })}
      </p>
    ) : null;
  }
  const value = own === WorkspaceKind.$zero ? FOLLOW : own;
  const statusOf = (kind: WorkspaceKind) =>
    kinds.find((one) => one.kind === kind);
  const words = (choice: string) =>
    choice === FOLLOW
      ? t("workspace.pcDefault", { kind: kindName(t, fallback) })
      : kindName(t, choice);
  return (
    <>
      <div className="flex items-center gap-3 rounded-xl border bg-card px-4 py-3 text-sm">
        <div className="flex flex-1 items-center justify-between gap-3">
          <div className="flex flex-col">
            <label htmlFor={id} className="font-semibold">
              {t("workspace.label")}
            </label>
            <span id={hint} className="text-xs text-muted-foreground">
              {t("workspace.hint")}
            </span>
          </div>
          <select
            id={id}
            aria-describedby={hint}
            value={value}
            onChange={(event) => {
              setFailure(undefined);
              setPicked(event.target.value);
            }}
            className="h-8 rounded-md border bg-background px-2 text-sm"
          >
            <option value={FOLLOW}>{words(FOLLOW)}</option>
            {offered.map((kind) => {
              const status = statusOf(kind);
              const lacks = status && !status.ready;
              return (
                <option key={kind} value={kind} disabled={lacks}>
                  {lacks
                    ? status.message
                      ? t("workspace.cannotRunWhy", {
                          kind: kindName(t, kind),
                          reason: status.message,
                        })
                      : t("workspace.cannotRun", {
                          kind: kindName(t, kind),
                        })
                    : kindName(t, kind)}
                </option>
              );
            })}
          </select>
        </div>
      </div>
      {unread && (
        <p role="alert" className="text-xs text-danger">
          {t("workspace.unreadable", { reason: unread })}
        </p>
      )}
      {picked && (
        <AskDialog
          bot={bot}
          now={now}
          title={t("workspace.askTitle", { name, kind: words(picked) })}
          action={saving ? t("workspace.changing") : t("workspace.change")}
          working={saving}
          failure={failure}
          confirm={() => void save(picked)}
          close={() => setPicked(undefined)}
        >
          <p className="text-sm">
            {bot.activity.current
              ? t("workspace.askWaits")
              : t("workspace.askRestarts")}
          </p>
        </AskDialog>
      )}
    </>
  );
}
