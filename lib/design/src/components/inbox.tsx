import type { ReactNode } from "react";

import { StageGlyph } from "../inbox/stage-glyph";

// The parts of the Inbox the web and the desktop draw alike: the list
// column and the head of what is open beside it. The words and the
// behaviour are the app's.

// The list column's name. On a phone it is the screen's one bar, with a
// line across the column, which its host pads by 2.
export function InboxHeading({
  title,
  as: Title = "h1",
  lead,
  children,
}: {
  title: string;
  as?: "h1" | "h2";
  // What stands before the title.
  lead?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <div className="flex min-h-14 shrink-0 items-center justify-between gap-3 px-3 max-md:-mx-2 max-md:min-h-13 max-md:border-b max-md:px-5">
      {lead}
      <Title className="min-w-0 flex-1 truncate text-lead leading-6 font-title">
        {title}
      </Title>
      {children}
    </div>
  );
}

// The classes of the two-part switch beside the heading, for the app's
// own tab list and tabs.
export const inboxSegments =
  "flex shrink-0 gap-0 rounded-row bg-foreground/6 p-0.75 group-data-horizontal/tabs:h-auto";
export const inboxSegment =
  "flex items-center justify-center gap-1 rounded-lg px-3 py-1 text-xs leading-4.75 font-medium whitespace-nowrap text-muted-foreground outline-none focus-visible:ring-3 focus-visible:ring-ring/50 aria-selected:bg-foreground/12 aria-selected:text-foreground touch:min-h-11";
// An app whose tabs are lib/design's own takes these as well.
export const inboxSegmentTab =
  "h-auto flex-none border-0 data-active:bg-foreground/12 dark:data-active:border-transparent dark:data-active:bg-foreground/12 group-data-[variant=default]/tabs-list:data-active:shadow-none";

// A group's heading: its icon and name, and how many it holds at the
// column's end. The person's own turn stands out.
export function InboxGroupHeading({
  icon,
  label,
  count,
  yours,
}: {
  icon?: ReactNode;
  label: string;
  count?: ReactNode;
  yours?: boolean;
}) {
  return (
    <h2
      className={`flex items-center justify-between gap-2 px-3 pt-2 pb-1.5 text-xs leading-4.75 ${yours ? "font-semibold text-foreground" : "font-normal text-muted-foreground"}`}
    >
      <span className="flex min-w-0 items-center gap-2">
        {icon}
        <span className="truncate">{label}</span>
      </span>
      {count !== undefined && (
        <span className="shrink-0 font-normal text-muted-foreground">
          {count}
        </span>
      )}
    </h2>
  );
}

export function InboxRule() {
  return <div aria-hidden className="mx-3 my-2 h-px shrink-0 bg-border" />;
}

// The row that opens the done tasks, in the place of their group.
export const inboxDone =
  "flex w-full items-center justify-between gap-2 rounded-row px-3 pt-2 pb-1.5 text-left text-xs leading-4.75 text-muted-foreground outline-none hover:bg-muted/60 focus-visible:ring-3 focus-visible:ring-ring/50 touch:min-h-11";

export function InboxDoneLabel({
  label,
  action,
}: {
  label: string;
  action?: string;
}) {
  return (
    <>
      <span className="flex items-center gap-2">
        <StageGlyph stage="done" />
        {label}
      </span>
      {action && <span>{action}</span>}
    </>
  );
}

// An organization's initial and name. It gives way before what stands
// beside it, keeping its initial and a few letters. `tint` is the
// organization's own (`orgColor`), where its ID is known.
export function OrgBadge({ name, tint }: { name: string; tint?: string }) {
  return (
    <span className="flex min-w-16 shrink-999 items-center gap-1.25 text-muted-foreground">
      <span
        aria-hidden
        className={`flex size-3.5 shrink-0 items-center justify-center rounded-sm text-badge font-semibold uppercase ${tint ?? "bg-foreground/13 text-foreground/90"}`}
      >
        {[...name][0]}
      </span>
      <span className="truncate">{name}</span>
    </span>
  );
}

// A person who is not a bot, in a row or a head of the Inbox.
export function InboxInitial({
  name,
  size = "row",
}: {
  name: string;
  size?: "row" | "head";
}) {
  return (
    <span
      aria-hidden
      className={`flex shrink-0 items-center justify-center rounded-full bg-foreground/8 text-xs text-muted-foreground uppercase ${size === "row" ? "size-9" : "size-9.5"}`}
    >
      {[...name][0]}
    </span>
  );
}

// The classes of a row, for the app's own button or link.
export const inboxRow =
  "flex w-full min-w-0 items-center gap-3.25 rounded-row px-3 py-2.5 text-left outline-none [--status-surface:var(--background)] hover:bg-muted/60 hover:[--status-surface:var(--muted)] focus-visible:ring-3 focus-visible:ring-ring/50 aria-[current]:bg-muted aria-[current]:[--status-surface:var(--muted)]";

// What a row says: the title and when; under that who sent it, their
// organization and why it came. A sender that is the organization is
// said once.
export function InboxRowBody({
  avatar,
  title,
  titleMark,
  unread,
  time,
  sender,
  organization,
  affiliation,
  reason,
}: {
  avatar: ReactNode;
  title: string;
  titleMark?: ReactNode;
  unread?: boolean;
  time?: ReactNode;
  sender?: string;
  organization?: string;
  // What stands in the organization's place.
  affiliation?: ReactNode;
  reason?: string;
}) {
  return (
    <>
      {avatar}
      <span className="flex min-w-0 flex-1 flex-col gap-0.75">
        <span className="flex items-center gap-2">
          <span
            className={`min-w-0 truncate text-sm ${unread ? "font-bold" : "font-row"}`}
          >
            {title}
          </span>
          {titleMark}
          {time && (
            <span className="ml-auto shrink-0 pl-1 text-xs leading-4.75 text-muted-foreground">
              {time}
            </span>
          )}
        </span>
        <span className="flex items-center gap-2.5 text-xs leading-4.75">
          {sender && (
            <span className="max-w-9/20 min-w-0 truncate text-foreground/90">
              {sender}
            </span>
          )}
          {affiliation ??
            (organization && organization !== sender && (
              <OrgBadge name={organization} />
            ))}
          {reason && (
            <span className="ml-auto max-w-9/20 shrink-0 truncate text-muted-foreground">
              {reason}
            </span>
          )}
        </span>
      </span>
    </>
  );
}

// The head of what is open: who it is from, and what can be done.
export function InboxDetailHead({
  avatar,
  name,
  affiliation,
  as: Name = "span",
  children,
}: {
  avatar: ReactNode;
  name: string;
  // A heading, where nothing below the head names what is open.
  as?: "h1" | "span";
  affiliation?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <header className="flex min-h-18 shrink-0 flex-wrap items-center gap-3 border-b px-8 py-2 max-md:px-4">
      {avatar}
      {/* The buttons take the next line before the name gets shorter
          than this. */}
      <div className="flex min-w-32 flex-1 flex-col text-xs leading-4.75">
        <Name className="truncate text-sm font-semibold">{name}</Name>
        {affiliation}
      </div>
      {children && (
        <div className="flex flex-wrap items-center gap-2">{children}</div>
      )}
    </header>
  );
}

// The classes of a button of the head, over the outline button.
export const inboxHeadAction =
  "h-auto rounded-action bg-transparent px-3 py-1.5 text-xs leading-4.75 font-normal touch:min-h-11 dark:bg-transparent";
