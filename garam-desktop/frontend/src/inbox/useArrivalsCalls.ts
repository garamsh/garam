import { useMemo } from "react";

import type { CoworkCore } from "../core/coworkCore";
import type { HubCore } from "../core/hub";
import type { Core } from "../core/place";
import { workTaskCalls } from "../core/workTasks";
import { readApplications } from "./applications";
import { type ArrivalsCalls, myInboxCalls } from "./arrivalsPort";
import { readSpam } from "./spam";

export interface ArrivalsOf {
  core: HubCore;
  cowork: CoworkCore;
  // Reads and answers the applications for the seats the person keeps.
  keeper?: Core;
  account?: string;
  organizations?: ReadonlyMap<string, string>;
}

// What the Inbox is read from, which the menu counts by too.
export function useArrivalsCalls({
  core,
  cowork,
  keeper,
  account,
  organizations,
}: ArrivalsOf): ArrivalsCalls {
  return useMemo(
    () => ({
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
      spam: keeper && ((links) => readSpam(keeper, links)),
      replyPage: async (org, page, thread, body) => {
        await cowork.comments!.add({ space: org, page }, { body, thread });
      },
    }),
    [core, cowork, keeper, account, organizations],
  );
}
