import { useState } from "react";

import { ComposeText, ComposeWindow } from "../components/compose-window";
import { useEnv } from "./env";
import type { TaskSummary } from "./model";

// What garam takes of a move's note.
const NOTE = 2000;

/**
 * Why a task is handed back, which garam does not take the move without
 * (ADR-0475). What was written stays until the task is handed back or it
 * is given up, so keep it mounted.
 */
export function ReturnWindow({
  task,
  send,
  close,
}: {
  // The one being handed back; the window is shut where there is none.
  task?: TaskSummary;
  send: (task: TaskSummary, note: string) => Promise<void>;
  close: () => void;
}) {
  const { t, why } = useEnv();
  const [notes, setNotes] = useState<ReadonlyMap<string, string>>(new Map());
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useState<{ id: string; line: string }>();
  if (!task) return null;

  const note = notes.get(task.id) ?? "";
  const ready = note.trim() !== "" && !sending;
  const keep = (text: string) =>
    setNotes((was) => new Map(was).set(task.id, text));
  const submit = async () => {
    if (!ready) return;
    setSending(true);
    setFailed(undefined);
    try {
      await send(task, note.trim());
      keep("");
      close();
    } catch (error) {
      setFailed({ id: task.id, line: why(error) });
    } finally {
      setSending(false);
    }
  };

  return (
    <ComposeWindow
      narrow
      label={t("taskPages.move.return")}
      close={close}
      cancel={{
        label: t("taskPages.cancel"),
        run: () => {
          keep("");
          setFailed(undefined);
          close();
        },
      }}
      submit={{
        label: t("taskPages.move.return"),
        run: () => void submit(),
        disabled: !ready,
        busy: sending,
      }}
    >
      <ComposeText
        alone
        autoFocus
        value={note}
        maxLength={NOTE}
        aria-label={t("taskPages.return.why")}
        placeholder={t("taskPages.return.why")}
        onChange={(event) => keep(event.target.value)}
        onKeyDown={(event) => {
          if (event.key !== "Enter" || event.nativeEvent.isComposing) return;
          if (!event.ctrlKey && !event.metaKey) return;
          event.preventDefault();
          void submit();
        }}
      />
      {failed?.id === task.id && (
        <p role="alert" className="px-6 pb-3 text-sm text-danger">
          {failed.line}
        </p>
      )}
    </ComposeWindow>
  );
}
