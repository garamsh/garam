import { ArrivalsProvider } from "@garam/design/arrivals/env";
import type { InboxRow } from "@garam/design/arrivals/model";
import { InboxScreen } from "@garam/design/arrivals/screen";
import type { Word } from "@garam/design/arrivals/words";
import { useEffect, useMemo, useState } from "react";

import type { CoworkCore } from "../core/coworkCore";
import type { HubCore } from "../core/hub";
import type { Core } from "../core/place";
import type { Registration } from "../core/registeredBots";
import { useFormat, useLanguage, useT } from "../i18n";
import { arrivalsWhen } from "../lib/arrivalsWhen";
import { message } from "../lib/message";
import { useBotsHere } from "../lib/platform";
import type { Word as AppWord } from "../messages.en";
import { type ArrivalsCalls, arrivalsPort, EVERY } from "./arrivalsPort";
import type { SeatCore } from "./InboxSeat";
import { CompanyData } from "./CompanyData";
import { EmailLeft } from "./EmailLeft";
import { EmailThread, threadOf } from "./EmailThread";
import { useArrivalsCalls } from "./useArrivalsCalls";
import { WaitingAnswer } from "./WaitingAnswer";

// The links a row or a linked page holds, in the forms garam and this
// PC write them.
const TASK = /^(?:task:|grn:([^/]+)\/iam\/task\/)([^#]+)/;
const PAGE =
  /^(?:page\/|grn:([^/]+)\/iam\/document\/)([^#]+)(?:#comment=(.+))?$/;
const BOT = /\/iam\/bot\/([^#/]+)(?!.*\/email-thread\/)/;

// The Inbox of ADR-0475, the screen the phone draws too.
export function ArrivalsPage({
  core,
  cowork,
  registrations,
  seats,
  organizations,
  newAccount,
  keeper,
  account,
  openTask,
  openPage,
  openChat,
  openLink,
  openCompanyData,
  calls,
}: {
  core: HubCore;
  cowork: CoworkCore;
  registrations?: () => Promise<Registration[]>;
  // Without it a seat's request is named and not answered.
  seats?: SeatCore;
  organizations?: ReadonlyMap<string, string>;
  newAccount?: () => void;
  // Reads and answers the applications for the seats the person keeps.
  keeper?: Core;
  account?: string;
  // The space is empty for a task of the person's own.
  openTask: (org: string, task: string) => void;
  openPage: (org: string, page: string, comment?: string) => void;
  openChat: (participant: string) => void;
  openLink: (url: string) => void;
  // Opens an organization's data in the console.
  openCompanyData?: (org: string) => void;
  calls?: ArrivalsCalls;
}) {
  const t = useT();
  const { spoken } = useLanguage();
  const format = useFormat();
  // Where no bot runs on this PC none of its own is written to.
  const botsHere = useBotsHere();
  const built = useArrivalsCalls({
    core,
    cowork,
    keeper,
    account,
    organizations,
  });
  // With no bot here and no messages on the server there is no one to
  // write to, and no new message is offered.
  const [offered, setOffered] = useState(false);
  const direct = (calls ?? built).direct;
  useEffect(() => {
    if (botsHere) return;
    let gone = false;
    let again: ReturnType<typeof setTimeout> | undefined;
    // Asked again until it is answered.
    const ask = () =>
      direct.recipients("").then(
        (read) => !gone && setOffered(read.offered),
        () => {
          if (!gone) again = setTimeout(ask, EVERY);
        },
      );
    void ask();
    return () => {
      gone = true;
      clearTimeout(again);
    };
  }, [botsHere, direct]);
  const port = useMemo(() => {
    const read = arrivalsPort(
      calls ?? built,
      (key) => t(key as AppWord),
      botsHere,
    );
    return botsHere || offered ? read : { ...read, compose: undefined };
  }, [calls, built, t, botsHere, offered]);
  const env = useMemo(() => {
    const follow = (link: string) => {
      const task = TASK.exec(link);
      if (task) return openTask(task[1] ?? "", task[2]!);
      const page = PAGE.exec(link);
      if (page) return openPage(page[1] ?? "", page[2]!, page[3]);
      const bot = BOT.exec(link);
      if (bot) return openChat(bot[1]!);
      openLink(link);
    };
    const when = arrivalsWhen(format, spoken);
    return {
      t: (word: Word, values?: Record<string, string>) => t(word, values),
      when,
      why: (error: unknown) => message(error, t),
      open: (row: InboxRow) =>
        row.held ? openChat(row.from!.id) : follow(row.link),
      openLink: follow,
      outside: openLink,
      headActions: (row: InboxRow) =>
        row.what === "company" && row.space && keeper && openCompanyData ? (
          <CompanyData
            core={keeper}
            org={row.space.id}
            open={openCompanyData}
          />
        ) : undefined,
      answer: (row: InboxRow, answered: () => void) =>
        row.held && !row.outcome ? (
          <WaitingAnswer
            core={core}
            cowork={cowork}
            registrations={registrations}
            seats={seats}
            organizations={organizations}
            newAccount={newAccount}
            keeper={keeper}
            account={account}
            held={row.held}
            answered={answered}
          />
        ) : undefined,
      body: (row: InboxRow, answered: () => void) => {
        if (row.what === "email_unowned" && row.space && keeper)
          return <EmailLeft core={keeper} org={row.space.id} />;
        const at = threadOf(row.link);
        return at && keeper ? (
          <EmailThread core={keeper} at={at} when={when} answered={answered} />
        ) : undefined;
      },
    };
  }, [
    t,
    spoken,
    format,
    core,
    cowork,
    registrations,
    seats,
    organizations,
    newAccount,
    keeper,
    account,
    openTask,
    openPage,
    openChat,
    openLink,
    openCompanyData,
  ]);
  return (
    <ArrivalsProvider env={env}>
      <InboxScreen port={port} />
    </ArrivalsProvider>
  );
}
