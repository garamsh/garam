import { Avatar, PartyFace } from "./InboxRow";
import { useT } from "../i18n";
import { useSpaceName } from "./InboxTasks";
import { type OrganizationNames } from "./organizationTags";
import { type Notice, type NoticeFrom, noticeSender } from "./inboxNotices";
import { useSenders } from "./useSenders";
import type { InboxReads } from "./useInboxReads";

// Who a notice is from, as its row and its head name it.
export function useNoticeFrom({
  organizations,
  names,
  isBot,
  from,
  standingOf,
}: {
  organizations: OrganizationNames;
  names: (id: string) => string;
  isBot: (id: string) => boolean;
  from: ReturnType<typeof useSenders>["from"];
  standingOf: InboxReads["standingOf"];
}) {
  const t = useT();
  const spaceName = useSpaceName();
  const noticeFrom = (one: Notice): NoticeFrom => {
    const id = noticeSender(one);
    if ("cowork" in one) {
      const { by } = one.cowork;
      const name = by.name || t("inbox.unknownSender");
      return {
        sender: name,
        organization: spaceName(one.cowork),
        note: undefined,
        avatar: (
          <PartyFace status={standingOf(one.cowork.org, by.id)} bot={by.bot}>
            <Avatar id={id} bot={by.bot} name={name} look={by.look} />
          </PartyFace>
        ),
      };
    }
    if ("address" in one)
      return {
        sender: id,
        organization: undefined,
        note: undefined,
        avatar: <Avatar id={id} bot={false} name={id} />,
      };
    // A cluster bot is named by the platform, which lists its cards.
    if ("card" in one && one.card.org) {
      const name = one.card.botName || names(id);
      return {
        sender: name,
        organization: one.card.orgName || one.card.org,
        note: undefined,
        avatar: <Avatar id={id} bot name={name} />,
      };
    }
    if ("seat" in one || "skills" in one || "application" in one) {
      const name = organizations.get(id) ?? id;
      return {
        sender: name,
        organization: undefined,
        note: undefined,
        avatar: <Avatar id={id} bot={false} name={name} />,
      };
    }
    const who: ReturnType<typeof from> =
      "orgMail" in one
        ? {
            sender: one.orgMail.senderName,
            organization: one.orgMail.organizationName,
          }
        : from(id, "answer" in one ? one.answer.last.id : undefined);
    const name = who.sender ?? who.organization ?? "?";
    const avatar = (
      <PartyFace status={standingOf(undefined, id)} bot={isBot(id)}>
        <Avatar id={id} bot={isBot(id)} name={name} />
      </PartyFace>
    );
    return { ...who, avatar };
  };
  return noticeFrom;
}
