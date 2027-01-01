import { XIcon } from "lucide-react";
import { type ComponentProps, type ReactNode, useState } from "react";

import { holdFocus } from "../cowork/editor/caret";
import { cn } from "../lib/class-names";
import { Button } from "../ui/button";
import { Dialog, DialogContent, DialogTitle } from "../ui/dialog";
import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";

interface Action {
  label: string;
  run: () => void;
  disabled?: boolean;
}

// The window in the middle of the screen that a task and a message are
// written in, whatever opens it. It is open while it is mounted: a press
// outside or Escape closes it, and what keeps the written text is
// whoever mounts it.
export function ComposeWindow({
  label,
  close,
  back,
  cancel,
  submit,
  narrow,
  children,
}: {
  // What a screen reader calls it.
  label: string;
  close: () => void;
  // Takes the focus on closing where what held it is gone.
  back?: () => HTMLElement | null;
  cancel: Action;
  // `busy` says it is on its way; `refused` that a press says what is
  // missing and does nothing else.
  submit: Action & { busy?: boolean; refused?: boolean };
  // For a question, which holds less than something written.
  narrow?: boolean;
  children: ReactNode;
}) {
  const [restore] = useState(() => holdFocus(back));
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent
        showCloseButton={false}
        aria-describedby={undefined}
        overlayClassName="bg-black/32 supports-backdrop-filter:backdrop-blur-none"
        className={cn(
          "flex max-h-[calc(100dvh-2rem)] flex-col gap-0 rounded-[14px] p-0 shadow-2xl",
          narrow ? "sm:max-w-110" : "sm:max-w-150",
        )}
        // The Escape that ends a composed character closes nothing.
        onEscapeKeyDown={(event) => {
          if (event.isComposing || event.keyCode === 229)
            event.preventDefault();
        }}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          restore();
        }}
      >
        <DialogTitle className="sr-only">{label}</DialogTitle>
        <div className="min-h-0 overflow-y-auto">{children}</div>
        <div className="flex justify-end gap-2 border-t px-6 py-3.5">
          <Button
            variant="outline"
            className="h-9 rounded-row px-4 text-sm touch:h-11"
            disabled={cancel.disabled}
            onClick={cancel.run}
          >
            {cancel.label}
          </Button>
          <Button
            className="h-9 rounded-row px-4 text-sm font-semibold touch:h-11"
            disabled={submit.disabled}
            aria-disabled={submit.refused || undefined}
            aria-busy={submit.busy}
            onClick={submit.run}
          >
            {submit.label}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

const BARE =
  "rounded-none border-0 bg-transparent px-6 shadow-none focus-visible:ring-0 dark:bg-transparent";

export function ComposeTitle(props: ComponentProps<typeof Input>) {
  return (
    <Input
      autoFocus
      className={cn(
        BARE,
        "h-12.5 pt-5.5 pb-0 text-xl font-semibold md:text-xl",
      )}
      {...props}
    />
  );
}

// The text under a title, or `alone` where it is all that is written.
export function ComposeText({
  alone,
  ...props
}: ComponentProps<typeof Textarea> & { alone?: boolean }) {
  return (
    <Textarea
      className={cn(
        BARE,
        "block resize-none pb-0 text-name leading-6 md:text-name",
        alone ? "min-h-46.5 pt-5.5" : "min-h-37.5 pt-2",
      )}
      {...props}
    />
  );
}

// What was added to the thing being written.
export function Attached({ children }: { children: ReactNode }) {
  return <div className="flex flex-wrap gap-2 px-6 pb-3">{children}</div>;
}

// The one row of what may be chosen and added. It wraps, unless a window
// keeps it to one line by letting a chip with a long name give way.
export function ChipRow({
  oneLine,
  children,
}: {
  oneLine?: boolean;
  children: ReactNode;
}) {
  return (
    <div
      className={cn(
        "flex gap-2 px-6 pb-4.5",
        oneLine ? "*:shrink-0" : "flex-wrap",
      )}
    >
      {children}
    </div>
  );
}

// A chip of a chosen name in a row of one line: it gives way, and the
// name is cut with an ellipsis.
export const GIVES =
  "min-w-0 shrink! *:data-[slot=select-value]:min-w-0";

// A chip that says what was chosen, or else what may be added.
export const chipClass = (set: boolean) =>
  cn(
    "inline-flex h-8 w-fit items-center gap-1.75 rounded-row border border-border px-2.75 text-sm whitespace-nowrap data-[size=default]:h-8 touch:h-11",
    set ? "font-medium text-foreground" : "font-normal text-muted-foreground",
  );

export function Chip({
  set = false,
  className,
  ...props
}: ComponentProps<typeof Button> & { set?: boolean }) {
  return (
    <Button
      variant="outline"
      className={cn(chipClass(set), className)}
      {...props}
    />
  );
}

// A chip of something added, with the button that takes it off again.
export function AddedChip({
  filled,
  remove,
  removeLabel,
  children,
}: {
  // Drawn on a ground, as a linked page is.
  filled?: boolean;
  remove: () => void;
  removeLabel: string;
  children: ReactNode;
}) {
  return (
    <span
      className={cn(
        chipClass(true),
        "max-w-full pr-1 [&>svg]:size-4 [&>svg]:shrink-0 [&>svg]:text-muted-foreground",
        filled && "border-transparent bg-muted",
      )}
    >
      {children}
      <Button
        variant="ghost"
        size="icon-xs"
        className="text-muted-foreground"
        aria-label={removeLabel}
        onClick={remove}
      >
        <XIcon aria-hidden />
      </Button>
    </span>
  );
}
