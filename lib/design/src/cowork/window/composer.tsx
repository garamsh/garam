import { type KeyboardEvent, useRef, useState } from "react";

import { Button } from "../../ui/button";
import { Textarea } from "../../ui/textarea";

// A box to write something short in and send it: Enter sends, Shift and
// Enter starts a line. What it holds stays there until it is sent;
// whoever mounts it keeps the text (useUnsent).
export function Composer({
  text,
  setText,
  label,
  sendLabel,
  refuse,
  send,
  tall,
  locked,
}: {
  text: string;
  setText: (text: string) => void;
  label: string;
  sendLabel: string;
  // Why the text cannot be sent, where it cannot.
  refuse?: (text: string) => string | undefined;
  // Answers whether it was sent; what was not stays in the box.
  send: (text: string) => Promise<boolean>;
  // The box that stands at the foot of a task beside a list.
  tall?: boolean;
  // Where something else is being sent, nothing is from here meanwhile.
  locked?: boolean;
}) {
  const [sending, setSending] = useState(false);
  const busy = useRef(false);
  const refusal = refuse?.(text);
  const ready = text.trim() !== "" && !refusal && !sending && !locked;

  const go = async () => {
    if (!ready || busy.current) return;
    busy.current = true;
    setSending(true);
    try {
      if (await send(text.trim())) setText("");
    } finally {
      busy.current = false;
      setSending(false);
    }
  };
  const keys = (e: KeyboardEvent) => {
    if (e.nativeEvent.isComposing || e.keyCode === 229) return;
    if (e.key !== "Enter" || e.shiftKey) return;
    e.preventDefault();
    void go();
  };

  return (
    <div className="flex flex-col gap-2">
      <Textarea
        rows={1}
        value={text}
        readOnly={sending || locked}
        aria-label={label}
        placeholder={label}
        aria-invalid={refusal ? true : undefined}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={keys}
        className={
          tall
            ? "min-h-12 resize-none rounded-xl px-4 py-3 dark:bg-transparent"
            : "min-h-10 resize-none rounded-row px-3 py-2 touch:min-h-11 dark:bg-transparent"
        }
      />
      {refusal && (
        <p role="alert" className="text-xs text-destructive">
          {refusal}
        </p>
      )}
      {text.trim() && (
        <Button
          size="sm"
          disabled={!ready}
          onClick={() => void go()}
          className="self-end touch:h-11"
        >
          {sendLabel}
        </Button>
      )}
    </div>
  );
}
