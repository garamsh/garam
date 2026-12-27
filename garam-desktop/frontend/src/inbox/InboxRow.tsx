import type { ReactNode } from "react";
import type { AnsweredLook } from "@garam/design/lib/bot-look";
import { StatusFace } from "@garam/design/components/status-mark";
import { InboxInitial, OrgBadge } from "@garam/design/components/inbox";
import { InboxListRow, type RowAction } from "@garam/design/inbox/row";
import { orgColor } from "@garam/design/lib/org-color";

import { HubAvatar } from "../components/HubAvatar";
import type { Standing } from "../core/hub";
import { useT } from "../i18n";
import { Affiliation, folded, StandingMark } from "./InboxThread";

// One row of the column: what it says and when; under that who sent it,
// their organization or what stands in its place, and why it came,
// which a plain message does not say.
export function Row({
  current,
  open,
  actions,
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
  actions?: readonly RowAction[];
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
  const t = useT();
  return (
    <InboxListRow
      current={current}
      open={open}
      actions={actions}
      more={t("inbox.more.row")}
      avatar={avatar}
      title={title}
      mark={dot}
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
  );
}

// A bot's avatar, or a person's initial, as a row or the head of what
// is open draws it.
// A face with how its party stands (ADR-0398), where that was read. Only
// a bot is ever at work.
export function PartyFace({
  status,
  bot,
  children,
}: {
  status?: string;
  bot: boolean;
  children: ReactNode;
}) {
  const t = useT();
  const known = (["online", "away", "offline", "working"] as const).find(
    (one) => one === status,
  );
  if (!known) return <>{children}</>;
  const shown =
    known === "away" || (!bot && known === "working") ? "online" : known;
  return (
    <StatusFace
      {...(bot
        ? { kind: "bot" as const, status: shown }
        : {
            kind: "person" as const,
            status: shown === "working" ? "online" : shown,
          })}
      size={36}
      label={t(`team.status.${shown}`)}
    >
      {children}
    </StatusFace>
  );
}

export function Avatar({
  id,
  bot,
  name,
  look,
  size = "row",
}: {
  id: string;
  bot: boolean;
  // A bot's, as garam answered it.
  look?: AnsweredLook | null;
  name: string;
  size?: "row" | "head";
}) {
  if (bot)
    return <HubAvatar id={id} look={look} size={size === "row" ? 36 : 38} />;
  return <InboxInitial name={name} size={size} />;
}
