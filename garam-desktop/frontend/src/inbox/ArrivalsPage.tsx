import { ArrivalsProvider } from "@garam/design/arrivals/env";
import type { InboxRow } from "@garam/design/arrivals/model";
import { InboxScreen } from "@garam/design/arrivals/screen";
import type { Word } from "@garam/design/arrivals/words";
import { useMemo } from "react";

import type { CoworkCore } from "../core/coworkCore";
import type { HubCore } from "../core/hub";
import type { Registration } from "../core/registeredBots";
import { workTaskCalls } from "../core/workTasks";
import { useFormat, useLanguage, useT } from "../i18n";
import { message } from "../lib/message";
import type { Word as AppWord } from "../messages.en";
import { type ArrivalsCalls, arrivalsPort, myInboxCalls } from "./arrivalsPort";
import { WaitingAnswer } from "./WaitingAnswer";

// The links a row or a linked page holds, in the forms garam and this
// PC write them.
const TASK = /^(?:task:|grn:([^/]+)\/iam\/task\/)([^#]+)/;
const PAGE =
  /^(?:page\/|grn:([^/]+)\/iam\/document\/)([^#]+)(?:#comment=(.+))?$/;
const BOT = /\/iam\/bot\/([^#/]+)/;

const DAY = 24 * 60 * 60 * 1000;

// The days from today to the day of `at`, in this PC's time.
const daysFrom = (at: Date) =>
  Math.round(
    (new Date(at).setHours(0, 0, 0, 0) - new Date().setHours(0, 0, 0, 0)) / DAY,
  );

// The Inbox of ADR-0475, the screen the phone draws too.
export function ArrivalsPage({
  core,
  cowork,
  registrations,
  openTask,
  openPage,
  openChat,
  openLink,
  calls,
}: {
  core: HubCore;
  cowork: CoworkCore;
  registrations?: () => Promise<Registration[]>;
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
  const port = useMemo(
    () =>
      arrivalsPort(
        calls ?? {
          ...myInboxCalls,
          tasks: workTaskCalls,
          sendMail: core.sendMail,
          participants: core.participants,
          exchanged: core.exchanged,
          replyPage: async (org, page, thread, body) => {
            await cowork.comments!.add({ space: org, page }, { body, thread });
          },
        },
        (key) => t(key as AppWord),
      ),
    [calls, core, cowork, t],
  );
  const env = useMemo(() => {
    const near = new Intl.RelativeTimeFormat(spoken, { numeric: "auto" });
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
      when: (at: string) => {
        const then = new Date(at);
        const from = daysFrom(then);
        if (from === 0)
          return format.time(then, { hour: "2-digit", minute: "2-digit" });
        if (from === -1) return near.format(from, "day");
        const year = then.getFullYear() !== new Date().getFullYear();
        return format.date(then, {
          year: year ? "numeric" : undefined,
          month: "short",
          day: "numeric",
        });
      },
      why: (error: unknown) => message(error, t),
      open: (row: InboxRow) =>
        row.held ? openChat(row.from!.id) : follow(row.link),
      openLink: follow,
      answer: (row: InboxRow, answered: () => void) =>
        row.held && !row.outcome ? (
          <WaitingAnswer
            core={core}
            cowork={cowork}
            registrations={registrations}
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
