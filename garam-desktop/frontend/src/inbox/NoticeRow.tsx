import { useContext } from "react";
import { InboxCardRow } from "@garam/design/inbox/card";
import { LinkOpener } from "../lib/linkOpener";
import type { RowAction } from "@garam/design/inbox/row";
import { SkillsProvider } from "@garam/design/skills/env";
import { SkillsWaitingRow } from "@garam/design/skills/waiting-row";

import type { SeatView } from "../core/registeredBots";
import type { useSkillsEnv } from "../skills/skillsPort";
import { sentWhen } from "../lib/sentWhen";
import { useFormat, useT } from "../i18n";
import { grantAsk } from "./GrantAsk";
import { Row } from "./InboxRow";
import { seatAt } from "./InboxSeat";
import { addressTitle } from "./SiteAddress";
import {
  firstLine,
  needsYou,
  type Notice,
  type NoticeFrom,
  reasonWord,
} from "./inboxNotices";
import type {
  HeldComment,
  HeldTask,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/bottool";
import { Move } from "../../bindings/github.com/garamsh/garam/lib/cowork";

export function NoticeRow({
  one,
  shownAs,
  current,
  open,
  actions,
  names,
  connectorName,
  toName,
  noName,
  mentioned,
  skillsEnv,
  botAt,
}: {
  one: Notice;
  shownAs: NoticeFrom;
  current: boolean;
  open: (pointer: boolean) => void;
  actions: RowAction[];
  names: (id: string) => string;
  connectorName: (id: string) => string;
  toName: (one: HeldTask) => string | undefined;
  noName: (organization: boolean, id: string) => string;
  mentioned: (one: HeldComment) => string;
  skillsEnv: ReturnType<typeof useSkillsEnv>;
  botAt: (seat: SeatView) => string;
}) {
  const openLink = useContext(LinkOpener);
  const t = useT();
  const format = useFormat();
  if ("skills" in one)
    return (
      <SkillsProvider env={skillsEnv}>
        <SkillsWaitingRow
          current={current}
          open={open}
          more={t("inbox.more.row")}
          bot={botAt(one.skills)}
          count={one.skills.skillsWaiting}
          organization={shownAs.sender}
          reason={t(reasonWord(one))}
          mark={t("inbox.needs")}
        />
      </SkillsProvider>
    );
  if ("card" in one)
    return (
      <InboxCardRow
        current={current}
        open={open}
        more={t("inbox.more.row")}
        card={one.card}
        contentLabel={t("card.from")}
        openLink={openLink}
        bot={shownAs.sender ?? names(one.card.bot)}
        avatar={shownAs.avatar}
        organization={shownAs.organization}
        time={
          <time dateTime={one.card.askedAt}>
            {sentWhen(one.card.askedAt, new Date(), format)}
          </time>
        }
        mark={t("inbox.needs")}
      />
    );
  const at =
    "ask" in one
      ? one.ask.askedAt
      : "grant" in one
        ? one.grant.askedAt
        : "held" in one
          ? one.held.sentAt
          : "heldTask" in one
            ? one.heldTask.heldAt
            : "heldComment" in one
              ? one.heldComment.heldAt
              : "address" in one
                ? // It says no time.
                  ""
                : "orgMail" in one
                  ? one.orgMail.sentAt
                  : "seat" in one
                    ? seatAt(one.seat)
                    : "application" in one
                      ? // The platform says no time of an application.
                        ""
                      : "cowork" in one
                        ? one.cowork.at
                        : one.answer.last.sentAt;
  return (
    <Row
      current={current}
      open={open}
      actions={actions}
      avatar={shownAs.avatar}
      title={
        "ask" in one
          ? one.ask.offer
            ? t("ask.apply", {
                bot: one.ask.offer.bot,
                organization: one.ask.offer.organization,
                name: one.ask.offer.name,
              })
            : firstLine(one.ask.question)
          : "grant" in one
            ? grantAsk(one.grant, names, connectorName, t)
            : "heldTask" in one
              ? t(
                  one.heldTask.move === Move.MoveAsk
                    ? "heldTask.ask"
                    : "heldTask.assign",
                  {
                    bot: names(one.heldTask.bot),
                    to:
                      toName(one.heldTask) ??
                      noName(one.heldTask.organization, one.heldTask.to),
                  },
                )
              : "heldComment" in one
                ? t(
                    one.heldComment.thread
                      ? "heldComment.reply"
                      : "heldComment.new",
                    {
                      bot: names(one.heldComment.bot),
                      to: mentioned(one.heldComment),
                    },
                  )
                : "address" in one
                  ? addressTitle(one.address, t)
                  : "held" in one
                    ? t("held.wants", {
                        sender: names(one.held.sender),
                        recipient: names(one.held.recipient),
                      })
                    : "orgMail" in one
                      ? one.orgMail.subject
                      : "application" in one
                        ? t("seat.applied.subject", {
                            member: one.application.seat.request!.member,
                            name: one.application.seat.name,
                          })
                        : "seat" in one
                          ? t(
                              one.seat.state === "filled"
                                ? "seat.request.changed"
                                : "seat.request.subject",
                              {
                                organization:
                                  shownAs.sender ?? one.seat.organization,
                                name: one.seat.terms.name,
                              },
                            )
                          : "cowork" in one
                            ? one.cowork.title || t("inbox.untitled")
                            : firstLine(one.answer.last.body)
      }
      sender={shownAs.sender}
      organization={shownAs.organization}
      org={
        "cowork" in one
          ? one.cowork.org
          : "orgMail" in one
            ? one.orgMail.organization
            : "seat" in one
              ? one.seat.organization
              : "application" in one
                ? one.application.org
                : undefined
      }
      note={shownAs.note}
      reason={t(reasonWord(one))}
      sentAt={at}
      when={at ? sentWhen(at, new Date(), format) : ""}
      dot={
        needsYou(one)
          ? t("inbox.needs")
          : "cowork" in one && !one.cowork.read
            ? t("inbox.unread")
            : undefined
      }
    />
  );
}
