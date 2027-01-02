import { useMemo } from "react";

import { DirectMessageService } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type { CoworkCore } from "../core/coworkCore";
import type { HubCore } from "../core/hub";
import type { Core } from "../core/place";
import { registeredBotCore } from "../core/registeredBots";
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
      direct: {
        recipients: (query) => DirectMessageService.Recipients(query),
        conversation: (org, withAddress, older) =>
          DirectMessageService.Conversation(org, withAddress, older),
        send: (draft) => DirectMessageService.Send(draft),
      },
      registrations: registeredBotCore.registrations,
      ownName: () => workTaskCalls.ownName(),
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
