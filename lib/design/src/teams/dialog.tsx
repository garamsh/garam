import { Button } from "../ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "../ui/dialog";
import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";
import { useState } from "react";

import { useEnv } from "./env";
import type { TeamsPort } from "./port";
import type { Team } from "./port";
import type { Person, Teamwork } from "./use-teams";

// The look of a select, as the desktop's other forms draw it.
const SELECT = "h-9 rounded-md border bg-background px-2 text-sm font-normal";

// A change to the teams that asks for something first. `parent` is the
// GRN of the team a new one is made under, empty at the top.
export type TeamChange =
  | { kind: "create"; parent: string }
  | { kind: "rename" | "move" | "add" | "delete" | "mail"; team: Team }
  | { kind: "remove"; team: Team; member: Person };

// Asks for what a change takes and makes it. The platform decides who
// may; its refusal is said here and the dialog stays.
export function TeamDialog({
  port,
  org,
  work,
  change,
  close,
  done,
}: {
  port: TeamsPort;
  org: string;
  work: Teamwork;
  change: TeamChange;
  close: () => void;
  // Called once the change is made.
  done: (change: TeamChange) => void;
}) {
  const { t, why } = useEnv();
  const teams = work.teams ?? [];
  const [name, setName] = useState(
    change.kind === "rename" ? change.team.name : "",
  );
  const [to, setTo] = useState(
    change.kind === "move" ? change.team.parent : "",
  );
  const [body, setBody] = useState("");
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
        return port.createTeam(org, name.trim(), change.parent);
      case "rename":
        return port.renameTeam(org, change.team.id, name.trim());
      case "move":
        return port.moveTeam(org, change.team.id, to);
      case "add":
        return port.addTeamMember(org, change.team.id, to);
      case "delete":
        return port.deleteTeam(org, change.team.id);
      case "mail":
        return port.mailTeam(org, change.team.id, body.trim());
      case "remove":
        return port.removeTeamMember(org, change.team.id, change.member.id);
    }
  };
  const complete =
    change.kind === "create" || change.kind === "rename"
      ? name.trim() !== ""
      : change.kind === "add"
        ? to !== ""
        : change.kind === "mail"
          ? body.trim() !== ""
          : true;
  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    if (!complete || busy) return;
    setBusy(true);
    setFailure(undefined);
    run().then(
      () => done(change),
      (error: unknown) => {
        setFailure(why(error));
        setBusy(false);
      },
    );
  };
  const values = {
    name: team?.name ?? "",
    member: change.kind === "remove" ? change.member.name : "",
  };
  const destroys = change.kind === "delete" || change.kind === "remove";

  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent className="gap-4 p-6">
        <DialogTitle className="text-xl font-bold break-words">
          {t(`team.${change.kind}.title`, values)}
        </DialogTitle>
        {change.kind === "delete" || change.kind === "remove" ? (
          <DialogDescription>{t(`team.${change.kind}.body`)}</DialogDescription>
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
          {change.kind === "mail" && (
            <label className="flex flex-col gap-1.5 text-sm font-medium">
              {t("team.mail.body")}
              <Textarea
                value={body}
                onChange={(event) => setBody(event.target.value)}
                maxLength={65536}
                className="max-h-72 min-h-32 font-normal"
                autoFocus
              />
            </label>
          )}
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {t(
                change.kind === "mail"
                  ? "team.mail.failed"
                  : "team.changeFailed",
                { reason: failure },
              )}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={close}>
              {t("team.cancel")}
            </Button>
            <Button
              type="submit"
              variant={destroys ? "destructive" : "default"}
              disabled={!complete || busy}
            >
              {change.kind === "remove"
                ? t("team.remove.confirm")
                : change.kind === "mail"
                  ? t("team.mail.send")
                  : t(`team.${change.kind}.action`)}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
