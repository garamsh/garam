import { HubAvatar } from "./HubAvatar";
import type { Standing } from "./hub";
import { Affiliation, folded, StandingMark } from "./InboxThread";

// One row of the column: what it says and when; under that who sent it,
// their organization or what stands in its place, and why it came,
// which a plain message does not say. Where the row is narrow the
// sender and the organization give way, the organization keeping the
// start of its name.
export function Row({
  current,
  open,
  avatar,
  title,
  sender,
  organization,
  note,
  standing,
  reason,
  sentAt,
  when,
  dot,
}: {
  current: boolean;
  // byPointer is false where the keyboard activated the row.
  open: (byPointer: boolean) => void;
  avatar: React.ReactNode;
  title: string;
  sender?: string;
  organization?: string;
  note?: string;
  standing?: Standing;
  reason?: string;
  // When it was said, where it was said at all.
  sentAt?: string;
  when?: string;
  dot?: string;
}) {
  return (
    <button
      type="button"
      onClick={(event) => open(event.detail > 0)}
      aria-current={current || undefined}
      className="flex w-full items-start gap-3 px-4 py-2.5 text-left hover:bg-muted/60 aria-[current]:bg-background aria-[current]:shadow-[inset_3px_0_0_var(--color-primary)]"
    >
      {avatar}
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="flex items-center gap-2">
          <span
            className={`min-w-0 truncate text-sm ${dot ? "font-bold" : "font-semibold"}`}
          >
            {title}
          </span>
          {dot && (
            <span
              role="img"
              aria-label={dot}
              className="size-2 shrink-0 rounded-full bg-primary"
            />
          )}
          {sentAt && (
            <time
              dateTime={sentAt}
              className="ml-auto shrink-0 text-xs text-muted-foreground"
            >
              {when}
            </time>
          )}
        </span>
        <span className="flex items-center gap-2 text-xs">
          {sender && (
            <span className="min-w-0 max-w-[45%] truncate text-foreground/80">
              {sender}
            </span>
          )}
          {folded(standing) ? (
            <StandingMark standing={standing} />
          ) : (
            <Affiliation organization={organization} note={note} />
          )}
          {reason && (
            <span className="ml-auto max-w-[45%] shrink-0 truncate text-muted-foreground">
              {reason}
            </span>
          )}
        </span>
      </span>
    </button>
  );
}

// A bot's avatar, or a person's initial.
export function Avatar({
  id,
  bot,
  name,
}: {
  id: string;
  bot: boolean;
  name: string;
}) {
  if (bot) return <HubAvatar id={id} size={32} />;
  return (
    <span
      aria-hidden
      className="flex size-8 shrink-0 items-center justify-center rounded-full bg-muted text-xs font-semibold text-muted-foreground"
    >
      {name.slice(0, 1).toUpperCase()}
    </span>
  );
}
