import type { ReactNode } from "react";

// What the pane beside the list says while nothing is chosen.
export function InboxChoose({ line }: { line: string }) {
  return (
    <p className="flex flex-1 items-center justify-center p-7 text-center text-sm text-muted-foreground">
      {line}
    </p>
  );
}

// Where what was opened from the list is read, under its head.
export function InboxReading({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-y-auto px-8 py-9 max-md:px-4">
      <div className="flex w-full max-w-3xl shrink-0 flex-col gap-3">
        {children}
      </div>
    </div>
  );
}

// A message read beside the list, under the head that says whom it is
// from: its subject where it has one, when it came and what it says. The
// app draws the text, and places what can be done under it.
export function InboxLetter({
  subject,
  when,
  children,
}: {
  subject?: string;
  when: ReactNode;
  children: ReactNode;
}) {
  return (
    <article className="flex w-full max-w-159 flex-col gap-3">
      {subject !== undefined && (
        <h1 className="screen-title wrap-anywhere">{subject}</h1>
      )}
      <p className="text-xs text-muted-foreground">{when}</p>
      <div className="text-read wrap-anywhere text-foreground/90 [&>div]:gap-2 [&>div]:leading-read">
        {children}
      </div>
    </article>
  );
}
