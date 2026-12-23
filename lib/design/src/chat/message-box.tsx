import { ArrowUpIcon } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";

import { cn } from "../lib/utils";
import { Button } from "../ui/button";
import { Textarea } from "../ui/textarea";

/**
 * The box a message is written in, inside the app's own form. Enter
 * sends and Shift+Enter breaks the line; an Enter that ends an input
 * method's composition, as in Korean, is neither.
 */
export function MessageBox({
  send,
  above,
  start,
  note,
  ...field
}: {
  send: { label: string; title: string; disabled: boolean };
  // What stands over the words, such as the files that go with them.
  above?: ReactNode;
  // What stands at the foot's start, such as a button that adds files.
  start?: ReactNode;
  // What is said beside the send button.
  note?: ReactNode;
} & Omit<ComponentProps<"textarea">, "className" | "onKeyDown">) {
  return (
    <div
      className={cn(
        "flex flex-col rounded-xl border border-edge py-1.75 pr-1.75 pl-3.75 focus-within:border-ring max-md:py-px max-md:pr-px",
        start ? "pl-1.75 max-md:pl-px" : "max-md:pl-3.75",
      )}
    >
      {above}
      {/* One row: what stands beside the words keeps to its foot. */}
      <div className="flex items-end gap-2">
        {start && (
          <span className="flex h-8 items-center max-md:h-11">{start}</span>
        )}
        <Textarea
          {...field}
          variant="bare"
          rows={1}
          className="max-h-40 min-h-8 min-w-0 flex-1 py-1.5 leading-5 max-md:min-h-11 max-md:py-2.5 max-md:leading-6"
          onKeyDown={(event) => {
            if (
              event.key !== "Enter" ||
              event.shiftKey ||
              event.nativeEvent.isComposing ||
              // Safari reports the Enter that ends a composition with
              // isComposing already false and this key code.
              event.keyCode === 229
            )
              return;
            event.preventDefault();
            if (!send.disabled) event.currentTarget.form?.requestSubmit();
          }}
        />
        {note && (
          <span className="flex h-8 max-w-48 min-w-0 items-center max-md:h-11">
            <span className="truncate text-xs text-muted-foreground">
              {note}
            </span>
          </span>
        )}
        <Button
          type="submit"
          size="icon"
          // The blue of the chosen design in both apps: an app may override
          // what the primary colour is.
          className="bg-brand text-brand-foreground hover:bg-brand/90 max-md:size-11"
          aria-label={send.label}
          title={send.title}
          disabled={send.disabled}
        >
          <ArrowUpIcon aria-hidden />
        </Button>
      </div>
    </div>
  );
}
