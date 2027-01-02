import { useCallback, useEffect, useRef, useState } from "react";

import { PanelFrame } from "../chat/panel";
import { TaskPage } from "./detail";
import { useEnv } from "./env";
import type { TaskPort } from "./port";
import { ReturnWindow } from "./return-window";
import { useTaskActs } from "./use-task-acts";

/**
 * One task beside what named it, as wide as the app's side panel. Escape
 * and its ✕ close it, and the focus goes back where it came from.
 */
export function TaskSide({
  port,
  id,
  resizeLabel,
  close,
}: {
  port: TaskPort;
  id: string;
  // What the edge that drags its width is called.
  resizeLabel: string;
  close: () => void;
}) {
  const { t, why } = useEnv();
  const [stamp, setStamp] = useState(0);
  const changed = useCallback(() => setStamp((n) => n + 1), []);
  useEffect(() => port.subscribe?.(changed), [port, changed]);
  const acts = useTaskActs(port, changed, close);
  const pane = useRef<HTMLDivElement>(null);
  // What had the focus before the panel opened, which gets it back.
  const from = useRef<Element>(null);
  useEffect(() => {
    from.current ??= document.activeElement;
    pane.current?.focus();
  }, [id]);
  useEffect(
    () => () => {
      const back = from.current;
      if (back instanceof HTMLElement && back.isConnected) back.focus();
    },
    [],
  );
  return (
    <PanelFrame resizeLabel={resizeLabel} aria-label={t("taskPages.title")}>
      <div
        ref={pane}
        tabIndex={-1}
        className="flex min-h-0 flex-1 flex-col focus-visible:ring-0"
        onKeyDown={(event) => {
          // Not out of a box being written in, nor out of a menu.
          if (
            event.key === "Escape" &&
            !event.defaultPrevented &&
            !(event.target as Element).closest("input, textarea, [role=menu]")
          )
            close();
        }}
      >
        {acts.failed && (
          <p role="alert" className="px-6 py-2 text-sm text-danger">
            {why(acts.failed.error)}
          </p>
        )}
        <TaskPage
          key={id}
          port={port}
          id={id}
          stamp={stamp}
          busy={acts.busy.has(id)}
          act={(call) => acts.act(id, call)}
          give={(one, bot) => acts.giving(one.id, () => port.give(one, bot))}
          move={acts.move}
          remove={acts.remove}
          back={close}
          changed={changed}
          side
        />
      </div>
      {acts.share.question}
      <ReturnWindow
        task={acts.returning}
        send={acts.handBack}
        close={() => acts.setReturning(undefined)}
      />
    </PanelFrame>
  );
}
