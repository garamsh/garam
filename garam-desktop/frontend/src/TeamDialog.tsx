import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@garam/design/ui/dialog";
import { Input } from "@garam/design/ui/input";
import { useState } from "react";

import { SELECT } from "./Groups";
import { useT } from "./i18n";
import { message } from "./message";
import type { Core } from "./place";
import type { Team } from "./teams";
import type { Teamwork } from "./useTeams";

// A change to the teams that asks for something first. `parent` is the
// GRN of the team a new one is made under, empty at the top.
export type TeamChange =
  | { kind: "create"; parent: string }
  | { kind: "rename" | "move" | "add" | "delete"; team: Team };

// Asks for what a change takes and makes it. The platform decides who
// may; its refusal is said here and the dialog stays.
export function TeamDialog({
  core,
  org,
  work,
  change,
  close,
  done,
}: {
  core: Core;
  org: string;
  work: Teamwork;
  change: TeamChange;
  close: () => void;
  // Called once the change is made.
  done: (change: TeamChange) => void;
}) {
  const t = useT();
  const teams = work.teams ?? [];
  const [name, setName] = useState(
    change.kind === "rename" ? change.team.name : "",
  );
  const [to, setTo] = useState(
    change.kind === "move" ? change.team.parent : "",
  );
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const team = change.kind === "create" ? undefined : change.team;
  // A team goes under no team of its own.
  const barred = new Set(team ? work.tree.within(team) : []);
  const held = new Set(team ? (work.members.get(team.id) ?? []) : []);
  const others = [...work.people.values()].filter((one) => !held.has(one.id));

  const run = () => {
    switch (change.kind) {
      case "create":
        return core.createTeam(org, name.trim(), change.parent);
      case "rename":
        return core.renameTeam(org, change.team.id, name.trim());
      case "move":
        return core.moveTeam(org, change.team.id, to);
      case "add":
        return core.addTeamMember(org, change.team.id, to);
      case "delete":
        return core.deleteTeam(org, change.team.id);
    }
  };
  const complete =
    change.kind === "create" || change.kind === "rename"
      ? name.trim() !== ""
      : change.kind === "add"
        ? to !== ""
        : true;
  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    if (!complete || busy) return;
    setBusy(true);
    setFailure(undefined);
    run().then(
      () => done(change),
      (error: unknown) => {
        setFailure(message(error, t));
        setBusy(false);
      },
    );
  };
  const values = { name: team?.name ?? "" };

  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent className="gap-4 p-6">
        <DialogTitle className="text-xl font-bold break-words">
          {t(`team.${change.kind}.title`, values)}
        </DialogTitle>
        {change.kind === "delete" ? (
          <DialogDescription>{t("team.delete.body")}</DialogDescription>
        ) : (
          <DialogDescription className="sr-only">
            {t(`team.${change.kind}.title`, values)}
          </DialogDescription>
        )}
        <form onSubmit={submit} className="flex flex-col gap-4">
          {(change.kind === "create" || change.kind === "rename") && (
            <label className="flex flex-col gap-1.5 text-sm font-medium">
              {t("team.name")}
              <Input
                value={name}
                onChange={(event) => setName(event.target.value)}
                className="font-normal"
                autoFocus
              />
            </label>
          )}
          {change.kind === "move" && (
            <label className="flex flex-col gap-1.5 text-sm font-medium">
              {t("team.move.under")}
              <select
                value={to}
                onChange={(event) => setTo(event.target.value)}
                className={SELECT}
              >
                <option value="">{t("team.move.top")}</option>
                {change.team.parent &&
                  !teams.some((one) => one.grn === change.team.parent) && (
                    <option value={change.team.parent}>
                      {t("team.move.unread")}
                    </option>
                  )}
                {teams
                  .filter((one) => !barred.has(one))
                  .map((one) => (
                    <option key={one.id} value={one.grn}>
                      {one.name}
                    </option>
                  ))}
              </select>
            </label>
          )}
          {change.kind === "add" && (
            <label className="flex flex-col gap-1.5 text-sm font-medium">
              {t("team.add.who")}
              <select
                value={to}
                onChange={(event) => setTo(event.target.value)}
                className={SELECT}
              >
                <option value="">{t("team.add.choose")}</option>
                {(["people", "bots"] as const).map((kind) => (
                  <optgroup key={kind} label={t(`team.kind.${kind}`)}>
                    {others
                      .filter((one) => one.bot === (kind === "bots"))
                      .map((one) => (
                        <option key={one.id} value={one.id}>
                          {one.name || one.id}
                        </option>
                      ))}
                  </optgroup>
                ))}
              </select>
            </label>
          )}
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {t("team.changeFailed", { reason: failure })}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={close}>
              {t("team.cancel")}
            </Button>
            <Button
              type="submit"
              variant={change.kind === "delete" ? "destructive" : "default"}
              disabled={!complete || busy}
            >
              {t(`team.${change.kind}.action`)}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
