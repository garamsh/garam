import { cn } from "../../lib/class-names";
import {
  type ClipboardEvent,
  type KeyboardEvent,
  type MouseEvent,
  type Ref,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { clean, escapeHtml } from "./caret";
import { composing } from "./composing";
import { drawLine } from "./safe-html";
import { tableAt } from "./table";

// A line of text written in place. The DOM holds what is being typed;
// the value is written back into it only when it changes from outside
// (a bot's writing, an undo), so the caret is never thrown. While a
// character is being composed nothing is reported and nothing is
// written back: the line reports itself once the character is finished
// (composing.ts).
export function Editable({
  html,
  onChange,
  onKeyDown,
  onPasteLines,
  onPasteOwn,
  onPasteFiles,
  onRefuseFiles,
  onClick,
  placeholder,
  className,
  plain,
  bare,
  label,
  readOnly,
  ref,
}: {
  html: string;
  onChange: (html: string) => void;
  onKeyDown?: (event: KeyboardEvent<HTMLDivElement>) => void;
  // Text of several lines pasted here: the first joins this line and
  // the rest become lines of their own.
  onPasteLines?: (lines: string[]) => void;
  // What this app copied, taken as what it was: true where it is taken.
  onPasteOwn?: (data: DataTransfer) => boolean;
  // Files pasted here: they become lines of their own after this one.
  onPasteFiles?: (files: File[]) => void;
  // Files pasted where they are not taken, with no words beside them.
  onRefuseFiles?: () => void;
  onClick?: (event: MouseEvent<HTMLDivElement>) => void;
  placeholder?: string;
  className?: string;
  // A title: no marks.
  plain?: boolean;
  // Words that are no line of the page: marks are drawn, and the tools
  // for a line's words leave them alone.
  bare?: boolean;
  label?: string;
  readOnly?: boolean;
  ref?: Ref<HTMLDivElement | null>;
}) {
  const el = useRef<HTMLDivElement>(null);
  useImperativeHandle<HTMLDivElement | null, HTMLDivElement | null>(
    ref,
    () => el.current,
    [],
  );

  // Whether the line takes writing. A line being composed keeps what
  // it was at the start until the character is finished: flipping it
  // under the caret ends the composition early.
  const [editable, setEditable] = useState(!readOnly);
  useLayoutEffect(() => {
    const node = el.current;
    const set = () => setEditable(!readOnly);
    if (node && composing.on && document.activeElement === node)
      composing.after(setEditable, set);
    else set();
  }, [readOnly]);

  const latest = useRef({ onChange, html });
  useLayoutEffect(() => {
    latest.current = { onChange, html };
  });

  useLayoutEffect(() => {
    const node = el.current;
    if (!node) return;
    if (composing.on && document.activeElement === node) return;
    const now = plain ? (node.textContent ?? "") : clean(node.innerHTML);
    if (now === html) return;
    if (plain) node.textContent = html;
    else drawLine(node, html);
  }, [html, plain]);

  const paste = (event: ClipboardEvent<HTMLDivElement>) => {
    event.preventDefault();
    if (onPasteOwn?.(event.clipboardData)) return;
    const files = [...event.clipboardData.files];
    if (files.length && onPasteFiles) return onPasteFiles(files);
    const text = event.clipboardData.getData("text/plain");
    if (!text) {
      if (files.length) onRefuseFiles?.();
      return;
    }
    const lines = text.replace(/\r/g, "").split("\n");
    if (lines.length > 1 && onPasteLines) {
      // A table goes in whole, so its header is not typed here first.
      if (tableAt(lines, 0)) return onPasteLines(lines);
      document.execCommand("insertText", false, lines[0]);
      onPasteLines(lines.slice(1));
      return;
    }
    if (plain) document.execCommand("insertText", false, lines.join(" "));
    else document.execCommand("insertHTML", false, escapeHtml(text));
  };

  return (
    <div
      ref={el}
      role="textbox"
      aria-label={label}
      aria-multiline={!plain}
      contentEditable={editable}
      aria-readonly={editable ? undefined : true}
      suppressContentEditableWarning
      spellCheck={false}
      data-placeholder={placeholder}
      data-empty={html === ""}
      data-marks={plain || bare ? undefined : ""}
      onInput={(event) => {
        const node = event.currentTarget;
        composing.after(node, () => {
          const now = plain ? (node.textContent ?? "") : clean(node.innerHTML);
          // An emptied line holds nothing, not the <br> a browser leaves
          // in it, so the placeholder's :empty holds.
          if (now === "" && node.firstChild) node.textContent = "";
          // A browser that ends composing before its last input reports
          // the same words twice; the page hears them once.
          if (now !== latest.current.html) latest.current.onChange(now);
        });
      }}
      onKeyDown={onKeyDown}
      onBlur={(event) => {
        // WebKit writes keys where the selection is, not where the focus
        // went: left in a title, letters typed into a menu opened from
        // beside it end up in the title. A window losing focus leaves
        // the line focused, and keeps its caret.
        const node = event.currentTarget;
        if (!plain || document.activeElement === node) return;
        const selection = window.getSelection();
        if (selection && node.contains(selection.anchorNode))
          selection.removeAllRanges();
      }}
      onClick={onClick}
      onPaste={paste}
      className={cn(
        "min-w-0 flex-1 cursor-text break-words whitespace-pre-wrap outline-none",
        "data-[empty=true]:before:pointer-events-none data-[empty=true]:before:text-muted-foreground data-[empty=true]:focus:before:content-[attr(data-placeholder)]",
        "[&_a]:cursor-pointer [&_a]:underline [&_a]:decoration-muted-foreground [&_a]:underline-offset-4 hover:[&_a]:decoration-foreground",
        "[&_[data-chip]]:rounded [&_[data-chip]]:px-1 [&_[data-chip]]:font-medium",
        "[&_[data-chip=node]]:bg-primary/10 [&_[data-chip=node]]:text-primary [&_[data-chip=node]]:no-underline",
        "[&_[data-chip=person]]:bg-accent [&_[data-chip=person]]:text-accent-foreground",
        "[&_code]:rounded [&_code]:bg-muted [&_code]:px-1 [&_code]:py-px [&_code]:font-mono [&_code]:text-[0.875em]",
        className,
      )}
    />
  );
}
