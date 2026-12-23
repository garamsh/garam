import type { AnsweredLook } from "@garam/design/lib/bot-look";
import {
  InboxInitial,
  inboxRow,
  InboxRowBody,
  OrgBadge,
} from "@garam/design/components/inbox";
import { orgColor } from "@garam/design/lib/org-color";

import { HubAvatar } from "./HubAvatar";
import type { Standing } from "./hub";
import { Affiliation, folded, StandingMark } from "./InboxThread";

// One row of the column: what it says and when; under that who sent it,
// their organization or what stands in its place, and why it came,
// which a plain message does not say.
export function Row({
  current,
  open,
  avatar,
  title,
  sender,
  organization,
  org,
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
  // The organization's ID, which its mark is tinted by.
  org?: string;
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
      className={inboxRow}
    >
      <InboxRowBody
        avatar={avatar}
        title={title}
        unread={!!dot}
        titleMark={
          dot && (
            <span
              role="img"
              aria-label={dot}
              className="size-2 shrink-0 rounded-full bg-primary"
            />
          )
        }
        time={sentAt && <time dateTime={sentAt}>{when}</time>}
        sender={sender}
        organization={organization}
        affiliation={
          folded(standing) ? (
            <StandingMark standing={standing} />
          ) : !organization && note ? (
            <Affiliation note={note} />
          ) : org && organization && organization !== sender ? (
            <OrgBadge name={organization} tint={orgColor(org)} />
          ) : undefined
        }
        reason={reason}
      />
    </button>
  );
}

// A bot's avatar, or a person's initial, as a row or the head of what
// is open draws it.
export function Avatar({
  id,
  bot,
  name,
  look,
  size = "row",
}: {
  id: string;
  bot: boolean;
  // A bot's that is not the hub's, as garam answered it.
  look?: AnsweredLook | null;
  name: string;
  size?: "row" | "head";
}) {
  if (bot)
    return <HubAvatar id={id} look={look} size={size === "row" ? 36 : 38} />;
  return <InboxInitial name={name} size={size} />;
}
