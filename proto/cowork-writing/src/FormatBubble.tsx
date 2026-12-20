import { cn } from "@garam/design/lib/utils";
import {
  BoldIcon,
  CodeIcon,
  ItalicIcon,
  StrikethroughIcon,
} from "lucide-react";
import { useEffect, useState } from "react";
import { createPortal } from "react-dom";

import { useT } from "./i18n";

// Marks for the words chosen: shown only while text in a line that can
// carry marks is selected, above the selection, and gone the moment
// the selection is. Ctrl+B and Ctrl+I do the same without it.
export function FormatBubble() {
  const { t } = useT();
  const [at, setAt] = useState<{ x: number; y: number } | null>(null);

  useEffect(() => {
    const follow = () => {
      const sel = getSelection();
      if (!sel || sel.isCollapsed || sel.rangeCount === 0) return setAt(null);
      const node = sel.anchorNode;
      const el = node instanceof Element ? node : node?.parentElement;
      const line = el?.closest("[data-marks][contenteditable=true]");
      if (!line || !line.contains(sel.focusNode)) return setAt(null);
      const rect = sel.getRangeAt(0).getBoundingClientRect();
      setAt({ x: rect.left + rect.width / 2, y: rect.top });
    };
    document.addEventListener("selectionchange", follow);
    return () => document.removeEventListener("selectionchange", follow);
  }, []);

  if (!at) return null;

  const mark = (command: string) => {
    if (command === "code") {
      const text = getSelection()?.toString() ?? "";
      const div = document.createElement("div");
      div.textContent = text;
      document.execCommand(
        "insertHTML",
        false,
        `<code>${div.innerHTML}</code>`,
      );
    } else {
      document.execCommand(command);
    }
  };
  const marks = [
    ["bold", BoldIcon, t("bold")],
    ["italic", ItalicIcon, t("italic")],
    ["strikeThrough", StrikethroughIcon, t("strike")],
    ["code", CodeIcon, t("code")],
  ] as const;

  return createPortal(
    <div
      role="toolbar"
      style={{ left: at.x, top: at.y - 8 }}
      className="fixed z-50 flex -translate-x-1/2 -translate-y-full animate-in gap-0.5 rounded-lg border bg-popover p-0.5 shadow-md duration-100 fade-in-0"
      // Pressing a mark must not take the selection away.
      onMouseDown={(e) => e.preventDefault()}
    >
      {marks.map(([command, Icon, label]) => (
        <button
          key={command}
          type="button"
          aria-label={label}
          title={label}
          onClick={() => mark(command)}
          className={cn(
            "flex size-8 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground [@media(pointer:coarse)]:size-11",
          )}
        >
          <Icon className="size-4" />
        </button>
      ))}
    </div>,
    document.body,
  );
}
