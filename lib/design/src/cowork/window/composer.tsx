import { type KeyboardEvent, useRef, useState } from "react";

import { Button } from "../../ui/button";
import { Textarea } from "../../ui/textarea";
import type { ReplyStore } from "../port/port";
import { useUnsent } from "./unsent";

// A box to write something short in and send it: Enter sends, Shift and
// Enter starts a line. What it holds stays there until it is sent, also
// where the window around it closes.
export function Composer({
  about,
  store,
  label,
  sendLabel,
  refuse,
  send,
}: {
  about: string;
  store?: ReplyStore;
  label: string;
  sendLabel: string;
  // Why the text cannot be sent, where it cannot.
  refuse?: (text: string) => string | undefined;
  // Answers whether it was sent; what was not stays in the box.
  send: (text: string) => Promise<boolean>;
}) {
  const [text, setText] = useUnsent(about, store);
  const [sending, setSending] = useState(false);
  const busy = useRef(false);
  const refusal = refuse?.(text);
  const ready = text.trim() !== "" && !refusal && !sending;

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
        readOnly={sending}
        aria-label={label}
        placeholder={label}
        aria-invalid={refusal ? true : undefined}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={keys}
        className="min-h-9 resize-none touch:min-h-11"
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
