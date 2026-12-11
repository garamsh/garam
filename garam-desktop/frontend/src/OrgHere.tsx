import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { SELECT } from "./Groups";
import { Kind } from "./hub";
import { message } from "./message";
import type { Joined } from "./organization";
import type { Core } from "./place";
import { usePolled } from "./usePolled";

// What this PC is to the organization: the bot that answers for it, the
// other bots it shows, and leaving.
export function OrgHere({
  core,
  org,
  changed,
}: {
  core: Core;
  org: Joined;
  // Called once the core has changed what the organization keeps.
  changed: () => void;
}) {
  const bots = (usePolled(core.participants).data ?? []).filter(
    (one) => one.kind === Kind.KindBot,
  );
  const [failure, setFailure] = useState<string>();
  const [leaving, setLeaving] = useState(false);
  const published = org.published ?? [];

  const change = (change: Promise<unknown>) =>
    change.then(
      () => {
        setFailure(undefined);
        changed();
      },
      (error) => setFailure(message(error)),
    );

  return (
    <section aria-label="This PC here" className="flex flex-col gap-4">
      <h1 className="pt-2 text-2xl font-bold tracking-tight">This PC here</h1>
      {bots.length === 0 ? (
        <p className="text-sm text-muted-foreground">No bot on this PC yet.</p>
      ) : (
        <>
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            Main bot
            <select
              value={org.representative}
              onChange={(event) =>
                void change(core.setRepresentative(org.id, event.target.value))
              }
              className={SELECT}
            >
              {bots.map(({ id, name }) => (
                <option key={id} value={id}>
                  {name}
                </option>
              ))}
            </select>
          </label>
          <fieldset className="flex flex-col gap-1.5">
            <legend className="text-sm font-medium">
              Bots shown to the organization
            </legend>
            <div className="flex flex-wrap gap-x-4 gap-y-2">
              {bots
                .filter(({ id }) => id !== org.representative)
                .map(({ id, name }) => (
                  <label key={id} className="flex items-center gap-2 text-sm">
                    <input
                      type="checkbox"
                      checked={published.includes(id)}
                      onChange={(event) =>
                        void change(
                          core.setPublished(
                            org.id,
                            event.target.checked
                              ? [...published, id]
                              : published.filter((one) => one !== id),
                          ),
                        )
                      }
                      className="size-4 accent-primary"
                    />
                    {name}
                  </label>
                ))}
            </div>
          </fieldset>
        </>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <div>
        <Button variant="outline" size="sm" onClick={() => setLeaving(true)}>
          Leave {org.name}
        </Button>
      </div>
      {leaving && (
        <AlertDialog open onOpenChange={(open) => !open && setLeaving(false)}>
          <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
            <AlertDialogTitle className="text-xl font-bold">
              Leave {org.name}?
            </AlertDialogTitle>
            <AlertDialogDescription>
              This PC’s bots and documents stay.
            </AlertDialogDescription>
            <div className="flex justify-end gap-2">
              <AlertDialogCancel>Cancel</AlertDialogCancel>
              <Button
                variant="destructive"
                onClick={() => {
                  setLeaving(false);
                  void change(core.leaveOrganization(org.id));
                }}
              >
                Leave
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </section>
  );
}
