import { ArrowUpIcon, SquareIcon } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";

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
  stop,
  ...field
}: {
  send: { label: string; title: string; disabled: boolean };
  // What stands over the words, such as the files that go with them.
  above?: ReactNode;
  // What stands at the foot's start, such as a button that adds files.
  start?: ReactNode;
  // What stands before the send button, such as the model that answers.
  note?: ReactNode;
  // Given while the bot works: with nothing written and nothing to send,
  // the button stops that work instead.
  stop?: { label: string; run: () => void };
} & Omit<ComponentProps<"textarea">, "className" | "onKeyDown">) {
  const stops = !!stop && send.disabled && !String(field.value ?? "").trim();
  return (
    <div className="flex flex-col rounded-composer border border-input py-2.5 pr-3 pl-4 focus-within:border-ring">
      {above}
      <Textarea
        {...field}
        variant="bare"
        rows={1}
        className="max-h-40 min-h-7 py-1 leading-5"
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
      <div className="flex h-8.5 items-center gap-3 text-muted-foreground">
        {start}
        <span className="ml-auto flex min-w-0 items-center gap-3">
          {note && (
            <span className="min-w-0 truncate text-caption">{note}</span>
          )}
          <Button
            // A button of its own, so a press that was to stop never
            // sends what is written as it lands.
            key={stops ? "stop" : "send"}
            type={stops ? "button" : "submit"}
            size="icon"
            // The mock's send is the ink of the page, not its blue.
            className="relative rounded-send bg-foreground text-background hover:bg-foreground/90 touch:after:absolute touch:after:-inset-1.5"
            aria-label={stops ? stop.label : send.label}
            title={stops ? stop.label : send.title}
            disabled={!stops && send.disabled}
            onClick={stops ? stop.run : undefined}
          >
            {stops ? (
              <SquareIcon aria-hidden className="size-3 fill-current" />
            ) : (
              <ArrowUpIcon aria-hidden />
            )}
          </Button>
        </span>
      </div>
    </div>
  );
}
