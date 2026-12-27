import { XIcon } from "lucide-react";

import { cn } from "../lib/class-names";
import { Button } from "../ui/button";

/** A message as a reply to it needs it. */
export interface Quotable {
  sender: string;
  body: string;
}

/** A reply, with what its server says of the message it answers. */
export interface Quoting extends Quotable {
  repliedTo?: string;
  quoted?: (Quotable & { again: boolean; quoted?: Quotable | null }) | null;
}

/**
 * What `message` quotes: nothing, the message it answers, or `unknown`
 * where that one is not loaded and the server does not say it. One that
 * only says the other's words again quotes what the other quotes.
 * `find` answers a loaded message by its identifier.
 */
export function quoteOf<Loaded extends Quoting>(
  message: Quoting,
  find: (id: string) => Loaded | undefined,
): Loaded | Quotable | "unknown" | undefined {
  if (!message.repliedTo) return undefined;
  const loaded = find(message.repliedTo);
  if (loaded) {
    const again =
      loaded.sender === message.sender && loaded.body === message.body;
    return again ? quoteOf(loaded, find) : loaded;
  }
  const said = message.quoted;
  if (!said) return "unknown";
  return said.again ? (said.quoted ?? undefined) : said;
}

/**
 * A quoted message on one line: who wrote it and how it starts. With
 * `remove`, the one the next message is going to quote.
 */
export function ChatQuote({
  author,
  text,
  remove,
  className,
}: {
  // Absent where the quoted message is unknown.
  author?: string;
  text: string;
  remove?: { label: string; press: () => void };
  className?: string;
}) {
  return (
    <div
      className={cn(
        "flex min-w-0 items-center gap-2 border-l-2 border-input pl-2 text-xs text-muted-foreground",
        className,
      )}
    >
      {author && (
        <span className="max-w-40 shrink-0 truncate font-name text-foreground">
          {author}
        </span>
      )}
      <span className="min-w-0 truncate">{text}</span>
      {remove && (
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          className="ml-auto max-md:size-10"
          aria-label={remove.label}
          title={remove.label}
          onClick={remove.press}
        >
          <XIcon aria-hidden />
        </Button>
      )}
    </div>
  );
}
