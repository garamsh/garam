import { ArrivalsProvider } from "@garam/design/arrivals/env";
import type { InboxRow } from "@garam/design/arrivals/model";
import { InboxScreen } from "@garam/design/arrivals/screen";
import type { Word } from "@garam/design/arrivals/words";
import { useMemo } from "react";

import type { CoworkCore } from "../core/coworkCore";
import type { HubCore } from "../core/hub";
import type { Core } from "../core/place";
import type { Registration } from "../core/registeredBots";
import { workTaskCalls } from "../core/workTasks";
import { useFormat, useLanguage, useT } from "../i18n";
import { arrivalsWhen } from "../lib/arrivalsWhen";
import { message } from "../lib/message";
import { useBotsHere } from "../lib/platform";
import type { Word as AppWord } from "../messages.en";
import { readApplications } from "./applications";
import { type ArrivalsCalls, arrivalsPort, myInboxCalls } from "./arrivalsPort";
import type { SeatCore } from "./InboxSeat";
import { WaitingAnswer } from "./WaitingAnswer";

// The links a row or a linked page holds, in the forms garam and this
// PC write them.
const TASK = /^(?:task:|grn:([^/]+)\/iam\/task\/)([^#]+)/;
const PAGE =
  /^(?:page\/|grn:([^/]+)\/iam\/document\/)([^#]+)(?:#comment=(.+))?$/;
const BOT = /\/iam\/bot\/([^#/]+)/;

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
  calls?: ArrivalsCalls;
}) {
  const t = useT();
  const { spoken } = useLanguage();
  const format = useFormat();
  // Where no bot runs on this PC there is none to write to.
  const botsHere = useBotsHere();
  const read = useMemo(
    () =>
      arrivalsPort(
        calls ?? {
          ...myInboxCalls,
          tasks: workTaskCalls,
          sendMail: core.sendMail,
          participants: core.participants,
          exchanged: core.exchanged,
          applications:
            keeper &&
            (() =>
              readApplications(keeper, account ?? "", [
                ...(organizations?.keys() ?? []),
              ])),
          replyPage: async (org, page, thread, body) => {
            await cowork.comments!.add({ space: org, page }, { body, thread });
          },
        },
        (key) => t(key as AppWord),
      ),
    [calls, core, cowork, keeper, account, organizations, t],
  );
  const port = useMemo(
    () => (botsHere ? read : { ...read, compose: undefined }),
    [read, botsHere],
  );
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
    return {
      t: (word: Word, values?: Record<string, string>) => t(word, values),
      when: arrivalsWhen(format, spoken),
      why: (error: unknown) => message(error, t),
      open: (row: InboxRow) =>
        row.held ? openChat(row.from!.id) : follow(row.link),
      openLink: follow,
      outside: openLink,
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
  ]);
  return (
    <ArrivalsProvider env={env}>
      <InboxScreen port={port} />
    </ArrivalsProvider>
  );
}
