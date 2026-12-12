import { useEffect, useId, useState } from "react";

import { AskDialog } from "./AskDialog";
import { message } from "./message";
import type { Bot, Core } from "./place";
import { KIND_WORDS, type KindStatus, WorkspaceKind } from "./workspaceKind";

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
      (error: unknown) =>
        setUnread(`Couldn’t read where it works: ${message(error)}`),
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
      setFailure(`Couldn’t change where it works: ${message(error)}`);
    } finally {
      setSaving(false);
    }
  };

  if (!held || own === undefined) {
    return unread ? (
      <p role="alert" className="text-xs text-danger">
        {unread}
      </p>
    ) : null;
  }
  const value = own === WorkspaceKind.$zero ? FOLLOW : own;
  const statusOf = (kind: WorkspaceKind) =>
    kinds.find((one) => one.kind === kind);
  const words = (choice: string) =>
    choice === FOLLOW
      ? `PC default (${KIND_WORDS[fallback]})`
      : KIND_WORDS[choice];
  return (
    <>
      <div className="flex items-center gap-3 rounded-xl border bg-card px-4 py-3 text-sm">
        <div className="flex flex-1 items-center justify-between gap-3">
          <div className="flex flex-col">
            <label htmlFor={id} className="font-semibold">
              Workspace
            </label>
            <span id={hint} className="text-xs text-muted-foreground">
              Where its work runs. Changing it waits for the bot’s current task,
              then restarts the bot.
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
            {Object.values(WorkspaceKind)
              .filter((kind) => kind !== WorkspaceKind.$zero)
              .map((kind) => {
                const status = statusOf(kind);
                const lacks = status && !status.ready;
                return (
                  <option key={kind} value={kind} disabled={lacks}>
                    {lacks
                      ? `${KIND_WORDS[kind]} (this PC can’t run it${status.message ? `: ${status.message}` : ""})`
                      : KIND_WORDS[kind]}
                  </option>
                );
              })}
          </select>
        </div>
      </div>
      {unread && (
        <p role="alert" className="text-xs text-danger">
          {unread}
        </p>
      )}
      {picked && (
        <AskDialog
          bot={bot}
          now={now}
          title={`Move ${name} to ${words(picked)}?`}
          action={saving ? "Changing…" : "Change workspace"}
          working={saving}
          failure={failure}
          confirm={() => void save(picked)}
          close={() => setPicked(undefined)}
        >
          <p className="text-sm">
            {bot.activity.current
              ? "The change waits for this task to end, then restarts the bot."
              : "Changing where it works restarts the bot."}
          </p>
        </AskDialog>
      )}
    </>
  );
}
