import { SeatApplication } from "@garam/design/seats/application";
import { ChatCard } from "@garam/design/chat/card/card";
import { useCallback, useMemo, useState } from "react";

import { Kind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import type { CoworkCore } from "../core/coworkCore";
import type { HubCore } from "../core/hub";
import type { Core } from "../core/place";
import type { Registration, SeatView } from "../core/registeredBots";
import { useT } from "../i18n";
import { nameOf } from "../lib/names";
import { usePolled } from "../lib/usePolled";
import { GrantAsk, grantAsk } from "./GrantAsk";
import { HeldCommentRequest } from "./HeldComment";
import { HeldMessage, HeldTaskRequest } from "./HeldMessage";
import { OwnerAsk } from "./OwnerAsk";
import { SiteAddressNotice } from "./SiteAddress";
import { InboxSeat, type SeatCore, seatKey } from "./InboxSeat";
import { seatsPort, useSeatsEnv } from "../teams/seatsPort";
import { seatSkillsPort, useSkillsEnv } from "../skills/skillsPort";
import { SeatSkills } from "@garam/design/skills/accept";
import { SkillsProvider } from "@garam/design/skills/env";
import {
  type Application,
  readApplications,
  SEATS_CHANGED,
} from "./applications";
import { useHeldNames } from "./useHeldNames";
import { useWaitingReads } from "./useWaitingReads";

const noSeats = async (): Promise<SeatView[]> => [];
const noApplications = async () => ({ list: [] as Application[] });
const noRegistrations = async (): Promise<Registration[]> => [];

// What waits on this PC, drawn in the place a row of it is answered:
// the whole of it, so that nothing is pressed before what goes to whom
// is read.
export function WaitingAnswer({
  core,
  cowork,
  registrations = noRegistrations,
  held: { source, id },
  answered,
  seats,
  organizations = new Map(),
  newAccount = () => {},
  keeper,
  account = "",
}: {
  core: HubCore;
  cowork?: CoworkCore;
  registrations?: () => Promise<Registration[]>;
  held: { source: string; id: string };
  // Told once it was answered, to read the lists again.
  answered: () => void;
  // The seats of the organizations and their answers, and the names of
  // the organizations by slug.
  seats?: SeatCore;
  organizations?: ReadonlyMap<string, string>;
  // Goes to Settings' AI accounts.
  newAccount?: () => void;
  // Answers the applications for the seats the person keeps.
  keeper?: Core;
  account?: string;
}) {
  const t = useT();
  const waiting = useWaitingReads(core);
  const participants = usePolled(core.participants).data;
  const connectors = usePolled(core.connectors).data;
  const registered = usePolled(registrations).data;
  const names = nameOf(participants);
  const heldNames = useHeldNames({
    cowork,
    registered,
    participants,
    heldTasks: waiting.heldTasks.data,
    heldComments: waiting.heldComments.data,
  });
  const seatsRead = usePolled(seats ? seats.seats : noSeats);
  const seatList = seatsRead.data;
  const seatsEnv = useSeatsEnv();
  const seatPort = useMemo(
    () => keeper && seatsPort(keeper, account),
    [keeper, account],
  );
  const skillsEnv = useSkillsEnv();
  const skillsPort = useMemo(
    () =>
      cowork?.skills && account
        ? seatSkillsPort(cowork.skills, account)
        : undefined,
    [cowork, account],
  );
  const [org = "", seatId = ""] = id.split("/");
  const applications = usePolled(
    useCallback(
      () =>
        keeper && source === "application"
          ? readApplications(keeper, account, [org])
          : noApplications(),
      [keeper, account, source, org],
    ),
  );
  const [said, say] = useState<string>();
  // The read that had the thing, and then the lists.
  const after = useCallback(
    (refresh: () => void) => () => {
      refresh();
      answered();
    },
    [answered],
  );
  const cards = useMemo(
    () => [...(waiting.cards.data ?? []), ...(waiting.orgCards.data ?? [])],
    [waiting.cards.data, waiting.orgCards.data],
  );
  const connectorName = (of: string) =>
    connectors?.find((one) => one.id === of)?.name ?? of;

  const body = () => {
    switch (source) {
      case "application": {
        const one = applications.data?.list.find((of) => of.seat.id === seatId);
        return (
          seatPort &&
          one && (
            <SeatApplication
              key={id}
              env={seatsEnv}
              port={seatPort}
              org={org}
              organization={organizations.get(org) ?? org}
              seat={one.seat}
              done={after(() => {
                applications.refresh();
                dispatchEvent(new Event(SEATS_CHANGED));
              })}
            />
          )
        );
      }
      case "seat": {
        const seat = seatList?.find((one) => seatKey(one) === id);
        return (
          seats &&
          seat && (
            <InboxSeat
              key={id}
              core={seats}
              seat={seat}
              organization={
                organizations.get(seat.organization) ?? seat.organization
              }
              bots={(participants ?? []).filter(
                (one) => one.kind === Kind.KindBot,
              )}
              addAccount={newAccount}
              done={after(seatsRead.refresh)}
            />
          )
        );
      }
      case "seat_skills": {
        const seat = seatList?.find((one) => seatKey(one) === id);
        return (
          skillsPort &&
          seat && (
            <SkillsProvider env={skillsEnv}>
              <SeatSkills
                key={id}
                port={skillsPort}
                org={seat.organization}
                seat={seat.id}
                bot={
                  participants?.find((one) => one.id === seat.bot)?.name ??
                  seat.terms.name
                }
                done={after(() => {
                  seatsRead.refresh();
                  dispatchEvent(new Event(SEATS_CHANGED));
                })}
              />
            </SkillsProvider>
          )
        );
      }
      case "org_card":
      case "card": {
        const card = cards.find((one) => one.id === id);
        return (
          card && (
            <ChatCard
              key={id}
              card={card}
              asker={names(card.bot)}
              port={waiting.cardPort}
            />
          )
        );
      }
      case "owner_ask": {
        const ask = waiting.asks.data?.find((one) => one.id === id);
        return (
          ask && (
            <OwnerAsk
              key={id}
              core={core}
              ask={ask}
              name={names(ask.bot)}
              done={after(waiting.asks.refresh)}
            />
          )
        );
      }
      case "grant": {
        const request = waiting.grants.data?.find((one) => one.id === id);
        return (
          request && (
            <GrantAsk
              key={id}
              core={core}
              request={request}
              title={grantAsk(request, names, connectorName, t)}
              done={after(waiting.grants.refresh)}
            />
          )
        );
      }
      case "held_message": {
        const held = waiting.held.data?.find((one) => one.id === id);
        return (
          held && (
            <HeldMessage
              key={id}
              core={core}
              held={held}
              names={names}
              done={after(waiting.held.refresh)}
              leave={answered}
            />
          )
        );
      }
      case "held_task": {
        const held = waiting.heldTasks.data?.find((one) => one.id === id);
        return (
          held && (
            <HeldTaskRequest
              key={id}
              core={core}
              held={held}
              bot={names(held.bot)}
              to={heldNames.toName(held)}
              noName={heldNames.noName(held.organization, held.to)}
              left={heldNames.hasLeft(held.organization, held.to)}
              said={say}
              done={after(waiting.heldTasks.refresh)}
              leave={answered}
            />
          )
        );
      }
      case "held_comment": {
        const held = waiting.heldComments.data?.find((one) => one.id === id);
        return (
          held && (
            <HeldCommentRequest
              key={id}
              core={core}
              comments={cowork?.comments}
              space={heldNames.spaceOf(held)}
              held={held}
              bot={names(held.bot)}
              to={heldNames.mentioned(held)}
              unsendable={heldNames.unmentionable(held)}
              mention={(who) =>
                heldNames.nameHeld(held.organization, who) ??
                heldNames.noName(held.organization, who)
              }
              said={say}
              done={after(waiting.heldComments.refresh)}
              leave={answered}
            />
          )
        );
      }
      case "site_address": {
        const one = waiting.addresses.data?.find((of) => of.host === id);
        return (
          one && (
            <SiteAddressNotice
              key={id}
              core={core}
              one={one}
              done={after(waiting.addresses.refresh)}
            />
          )
        );
      }
    }
    return undefined;
  };

  return (
    <div className="mt-4">
      {body()}
      {said && <p role="status">{said}</p>}
    </div>
  );
}
