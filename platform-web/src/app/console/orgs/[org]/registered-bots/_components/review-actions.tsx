"use client";

import {
  approveBotRegistration,
  endBotRegistration,
  type RegistrationState,
} from "@/features/orgs/actions";
import {
  fill,
  type Copy,
} from "@/app/console/orgs/[org]/registered-bots/_components/copy";
import { useHydrated } from "@/hooks/use-hydrated";
import { Button } from "@garam/design/ui/button";

import { ActionDialog } from "../../../../_components/action-dialog";

const initialState: RegistrationState = { status: "idle" };

/**
 * What an administrator does with one registration: accept the SOUL
 * version read on the page, refuse an open request, or end an active
 * registration. None of it turns on where the bot runs.
 */
export function ReviewActions({
  org,
  bot,
  state,
  soulVersion,
  copy,
}: {
  org: string;
  bot: string;
  state: "requested" | "invited" | "active";
  soulVersion: number | undefined;
  copy: Copy;
}) {
  const hydrated = useHydrated();
  const fields = { org, bot };
  return (
    <div className="flex flex-wrap gap-2">
      {state === "requested" && soulVersion !== undefined && (
        <ActionDialog
          trigger={<Button disabled={!hydrated}>{copy.accept}</Button>}
          title={copy.acceptTitle}
          description={
            <p>{fill(copy.acceptBody, { version: String(soulVersion) })}</p>
          }
          action={approveBotRegistration}
          initialState={initialState}
          fields={{ ...fields, soulVersion }}
          confirmLabel={copy.accept}
          dismissLabel={copy.acceptDismiss}
          pendingLabel={copy.acceptPending}
          done={(next) => next.status === "done"}
        />
      )}
      {state !== "active" && (
        <ActionDialog
          trigger={
            <Button variant="outline" disabled={!hydrated}>
              {copy.refuse}
            </Button>
          }
          title={copy.refuseTitle}
          description={<p>{copy.refuseBody}</p>}
          action={endBotRegistration}
          initialState={initialState}
          fields={fields}
          confirmLabel={copy.refuse}
          dismissLabel={copy.refuseDismiss}
          pendingLabel={copy.refusePending}
          destructive
          done={(next) => next.status === "done"}
        />
      )}
      {state === "active" && (
        <ActionDialog
          trigger={
            <Button variant="outline" disabled={!hydrated}>
              {copy.end}
            </Button>
          }
          title={copy.endTitle}
          description={<p>{copy.endBody}</p>}
          action={endBotRegistration}
          initialState={initialState}
          fields={fields}
          confirmLabel={copy.end}
          dismissLabel={copy.endDismiss}
          pendingLabel={copy.endPending}
          destructive
          done={(next) => next.status === "done"}
        />
      )}
    </div>
  );
}
