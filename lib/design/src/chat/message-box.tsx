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
    <div className="flex flex-col rounded-composer border bg-card py-2.5 pr-2.5 pl-3.5 shadow-xs focus-within:border-ring">
      {above}
      <Textarea
        {...field}
        variant="bare"
        className="max-h-40 min-h-10"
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
      <div className="flex items-center gap-2">
        {start}
        {note && (
          <span className="ml-auto min-w-0 truncate text-xs text-muted-foreground">
            {note}
          </span>
        )}
        <Button
          type="submit"
          size="icon"
          // The blue of the chosen design in both apps: an app may override
          // what the primary colour is.
          className={cn(
            "bg-brand text-brand-foreground hover:bg-brand/90 max-md:size-11",
            !note && "ml-auto",
          )}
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
