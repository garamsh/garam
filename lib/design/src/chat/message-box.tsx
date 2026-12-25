import { ArrowUpIcon } from "lucide-react";
import { type ComponentProps, type ReactNode, useState } from "react";

import { Button } from "../ui/button";
import { Textarea } from "../ui/textarea";

/**
 * The box a message is written in, inside the app's own form. Enter
 * sends and Shift+Enter breaks the line; an Enter that ends an input
 * method's composition, as in Korean, is neither.
 *
 * A suggestion stands faintly in the box while it is empty. Tab, or a
 * touch of the box, hands it to take and sends nothing; once anything
 * is written it does not come back (ADR-0424).
 */
export function MessageBox({
  send,
  above,
  start,
  note,
  suggestion,
  take,
  ...field
}: {
  send: { label: string; title: string; disabled: boolean };
  // What stands over the words, such as the files that go with them.
  above?: ReactNode;
  // What stands at the foot's start, such as a button that adds files.
  start?: ReactNode;
  // What stands before the send button, such as the model that answers.
  note?: ReactNode;
  // What the person might say next, and what puts it in the box.
  suggestion?: string;
  take?: (suggestion: string) => void;
} & Omit<
  ComponentProps<"textarea">,
  "className" | "onKeyDown" | "onPointerUp"
>) {
  // The suggestion that writing took away.
  const [spent, setSpent] = useState<string>();
  if (field.value && suggestion && spent !== suggestion) setSpent(suggestion);
  const offered = !field.value && suggestion !== spent ? suggestion : undefined;
  return (
    <div className="flex flex-col rounded-composer border border-input py-2.5 pr-3 pl-4 focus-within:border-ring">
      {above}
      <Textarea
        {...field}
        placeholder={offered || field.placeholder}
        variant="bare"
        rows={1}
        className="max-h-40 min-h-7 py-1 leading-5"
        onPointerUp={(event) => {
          // A phone has no Tab key.
          if (offered && event.pointerType === "touch") take?.(offered);
        }}
        onKeyDown={(event) => {
          if (
            event.key === "Tab" &&
            offered &&
            !event.shiftKey &&
            !event.ctrlKey &&
            !event.altKey &&
            !event.metaKey &&
            !event.nativeEvent.isComposing
          ) {
            event.preventDefault();
            take?.(offered);
            return;
          }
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
      <div className="flex h-8.5 items-center gap-3 text-muted-foreground">
        {start}
        <span className="ml-auto flex min-w-0 items-center gap-3">
          {note && (
            <span className="min-w-0 truncate text-caption">{note}</span>
          )}
          <Button
            type="submit"
            size="icon"
            // The mock's send is the ink of the page, not its blue.
            className="relative rounded-send bg-foreground text-background hover:bg-foreground/90 touch:after:absolute touch:after:-inset-1.5"
            aria-label={send.label}
            title={send.title}
            disabled={send.disabled}
          >
            <ArrowUpIcon aria-hidden />
          </Button>
        </span>
      </div>
    </div>
  );
}
