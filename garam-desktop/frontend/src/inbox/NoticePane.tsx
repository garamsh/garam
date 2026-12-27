import { InboxCardPane } from "@garam/design/inbox/card";
import { SeatApplication } from "@garam/design/seats/application";
import { SeatSkills } from "@garam/design/skills/accept";
import { SkillsProvider } from "@garam/design/skills/env";
import { InboxReading } from "@garam/design/inbox/reading";
import { Button } from "@garam/design/ui/button";

import type { CoworkCore } from "../core/coworkCore";
import { GrantAsk, grantAsk } from "./GrantAsk";
import { HeldCommentRequest } from "./HeldComment";
import { HeldMessage, HeldTaskRequest } from "./HeldMessage";
import { type HubCore } from "../core/hub";
import { useT } from "../i18n";
import { InboxSeat, type SeatCore, seatKey } from "./InboxSeat";
import { SEATS_CHANGED } from "./applications";
import { ChatRow, DetailHead } from "./InboxThread";
import { OwnerAsk } from "./OwnerAsk";
import { type OrganizationNames } from "./organizationTags";
import { type SeatView } from "../core/registeredBots";
import { TASK_CHANGED } from "../core/tasks";
import { SiteAddressNotice } from "./SiteAddress";
import { type Notice, type NoticeFrom, noticeKey } from "./inboxNotices";
import { Answer, OrgMailRead } from "./Letters";
import { useHeldNames } from "./useHeldNames";
import type { InboxReads } from "./useInboxReads";

// The notice that is opened: what it says, and what answers it.
export function NoticePane({
  notice,
  core,
  inbox,
  heldNames,
  shownAs,
  cowork,
  seats,
  organizations,
  openChat,
  openCowork,
  openAccounts,
  botAt,
  openConversation,
  unopened,
  said,
  leave,
}: {
  notice: Notice;
  core: HubCore;
  inbox: InboxReads;
  heldNames: ReturnType<typeof useHeldNames>;
  shownAs: NoticeFrom;
  cowork?: CoworkCore;
  seats?: SeatCore;
  organizations: OrganizationNames;
  openChat?: (participant: string, message: string) => void;
  openCowork?: (space: string, page: string, comment?: string) => void;
  openAccounts: () => void;
  // A seat's bot by the name the owner knows it by.
  botAt: (seat: SeatView) => string;
  openConversation: (one: Notice) => void;
  // Why the notice of a comment last pressed opened no page.
  unopened?: string;
  // Says what came of a decision of a held task or comment.
  said: (said: string | undefined) => void;
  leave: () => void;
}) {
  const t = useT();
  const {
    names,
    connectorName,
    asks,
    grants,
    held,
    heldTasks,
    heldComments,
    addresses,
    cardPort,
    seatPort,
    seatsEnv,
    applications,
    seatsRead,
    seatSkills,
    skillsEnv,
    ownBots,
  } = inbox;
  const {
    nameHeld,
    hasLeft,
    noName,
    toName,
    mentioned,
    unmentionable,
    spaceOf,
  } = heldNames;
  if ("card" in notice)
    return (
      <div className="flex h-full min-h-0 flex-col">
        <InboxCardPane
          key={notice.card.id}
          card={notice.card}
          bot={shownAs.sender ?? names(notice.card.bot)}
          avatar={shownAs.avatar}
          organization={shownAs.organization}
          port={cardPort}
          openChat={() => openChat?.(notice.card.bot, "")}
        />
      </div>
    );
  return (
    <div className="flex h-full min-h-0 flex-col">
      <DetailHead
        avatar={shownAs.avatar}
        name={shownAs.sender ?? shownAs.organization ?? ""}
        organization={shownAs.sender ? shownAs.organization : undefined}
        note={shownAs.note}
      />
      <InboxReading>
        {"ask" in notice && (
          <OwnerAsk
            key={notice.ask.id}
            core={core}
            ask={notice.ask}
            name={names(notice.ask.bot)}
            done={asks.refresh}
            reply={openChat && ((bot) => openChat(bot, ""))}
          />
        )}
        {"grant" in notice && (
          <GrantAsk
            key={notice.grant.id}
            core={core}
            request={notice.grant}
            title={grantAsk(notice.grant, names, connectorName, t)}
            done={grants.refresh}
          />
        )}
        {"held" in notice && (
          <HeldMessage
            key={notice.held.id}
            core={core}
            held={notice.held}
            names={names}
            done={held.refresh}
            leave={leave}
          />
        )}
        {"heldTask" in notice && (
          <HeldTaskRequest
            key={notice.heldTask.id}
            core={core}
            held={notice.heldTask}
            bot={names(notice.heldTask.bot)}
            to={toName(notice.heldTask)}
            noName={noName(notice.heldTask.organization, notice.heldTask.to)}
            left={hasLeft(notice.heldTask.organization, notice.heldTask.to)}
            said={said}
            done={heldTasks.refresh}
            leave={leave}
          />
        )}
        {"heldComment" in notice && (
          <HeldCommentRequest
            key={notice.heldComment.id}
            core={core}
            comments={cowork?.comments}
            space={spaceOf(notice.heldComment)}
            held={notice.heldComment}
            bot={names(notice.heldComment.bot)}
            to={mentioned(notice.heldComment)}
            unsendable={unmentionable(notice.heldComment)}
            mention={(id) =>
              nameHeld(notice.heldComment.organization, id) ??
              noName(notice.heldComment.organization, id)
            }
            said={said}
            done={heldComments.refresh}
            leave={leave}
          />
        )}
        {"address" in notice && (
          <SiteAddressNotice
            key={notice.address.host}
            core={core}
            one={notice.address}
            head="h1"
            done={addresses.refresh}
          />
        )}
        {"orgMail" in notice && <OrgMailRead mail={notice.orgMail} />}
        {"application" in notice && seatPort && (
          <SeatApplication
            key={noticeKey(notice)}
            env={seatsEnv}
            port={seatPort}
            org={notice.application.org}
            organization={
              organizations.get(notice.application.org) ??
              notice.application.org
            }
            seat={notice.application.seat}
            done={() => {
              applications.refresh();
              dispatchEvent(new Event(SEATS_CHANGED));
            }}
          />
        )}
        {"seat" in notice && seats && (
          <InboxSeat
            key={seatKey(notice.seat)}
            core={seats}
            seat={notice.seat}
            organization={
              organizations.get(notice.seat.organization) ??
              notice.seat.organization
            }
            bots={ownBots}
            addAccount={openAccounts}
            done={() => {
              seatsRead.refresh();
              dispatchEvent(new Event(SEATS_CHANGED));
              // The count beside the menu is read again with it.
              dispatchEvent(new Event(TASK_CHANGED));
            }}
          />
        )}
        {"skills" in notice && seatSkills && (
          <SkillsProvider env={skillsEnv}>
            <SeatSkills
              key={noticeKey(notice)}
              port={seatSkills}
              org={notice.skills.organization}
              seat={notice.skills.id}
              bot={botAt(notice.skills)}
              done={() => {
                seatsRead.refresh();
                dispatchEvent(new Event(SEATS_CHANGED));
                // The count beside the menu is read again with
                // it.
                dispatchEvent(new Event(TASK_CHANGED));
              }}
            />
          </SkillsProvider>
        )}
        {"answer" in notice && <Answer last={notice.answer.last} />}
        {"cowork" in notice && (
          <>
            <h1 className="screen-title wrap-anywhere">
              {notice.cowork.title || t("inbox.untitled")}
            </h1>
            {openCowork && notice.cowork.page && (
              <Button
                variant="outline"
                size="sm"
                className="self-start"
                onClick={() => {
                  if (notice.cowork.thread) openConversation(notice);
                  else
                    openCowork(
                      notice.cowork.org ?? "",
                      notice.cowork.page ?? "",
                    );
                }}
              >
                {t("inbox.openInCowork")}
              </Button>
            )}
            {notice.cowork.share && (
              <p className="text-sm text-muted-foreground">
                {t("inbox.sharedElsewhere")}
              </p>
            )}
            {unopened && (
              <p role="alert" className="text-xs text-danger">
                {unopened}
              </p>
            )}
          </>
        )}
        {"answer" in notice && openChat && (
          <ChatRow
            name={names(notice.answer.with)}
            open={() => openChat(notice.answer.with, notice.answer.last.id)}
          />
        )}
        {"answer" in notice && (
          <p className="text-xs text-muted-foreground">
            {t("inbox.pointsThere")}
          </p>
        )}
      </InboxReading>
    </div>
  );
}
