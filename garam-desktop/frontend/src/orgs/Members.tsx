import {
  AlertDialog,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { useHeld } from "@garam/design/hooks/use-held";
import {
  ANY,
  type Choice,
  type MemberRow,
  MembersSettings,
  type RowAction,
} from "@garam/design/settings/members";
import { Button } from "@garam/design/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@garam/design/ui/dialog";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@garam/design/ui/select";
import { useCallback, useEffect, useState, type ReactNode } from "react";

import { useT } from "../i18n";
import { InSettings } from "../settings/InSettings";
import { message } from "../lib/message";
import { useRead } from "../lib/useRead";
import type { Word } from "../messages.en";
import type { Member } from "../core/organization";
import type { Core } from "../core/place";
import type { Team } from "../core/teamCore";

const ROLES: Record<string, Word> = {
  owner: "members.owner",
  admin: "members.admin",
  member: "members.member",
};

// The words of each act's confirmation.
const WORDS: Record<Asked["act"], { title: Word; ask: Word; confirm: Word }> = {
  role: {
    title: "members.roleTitle",
    ask: "members.roleAsk",
    confirm: "members.roleConfirm",
  },
  remove: {
    title: "members.remove",
    ask: "members.removeAsk",
    confirm: "members.removeConfirm",
  },
  transfer: {
    title: "members.transfer",
    ask: "members.transferAsk",
    confirm: "members.transferConfirm",
  },
};

// What an act on one member is waiting to be confirmed.
type Asked =
  | { member: Member; act: "remove" | "transfer" }
  | { member: Member; act: "role"; role: string };

// The organization's people with their roles, for an owner or an admin
// (ADR-0241). An owner changes any role, removes anyone and hands
// ownership over; an admin changes members and admins only. The
// platform refuses the rest and the last owner's going.
export function Members({
  core,
  org,
  role,
  action,
  invitations,
}: {
  core: Pick<
    Core,
    | "members"
    | "setMemberRole"
    | "removeMember"
    | "transferOwnership"
    | "teams"
    | "teamMembers"
    | "addTeamMember"
  >;
  org: string;
  // What the signed-in account is to the organization.
  role: string;
  // What stands at the right of the title.
  action?: ReactNode;
  // The invitations that wait.
  invitations?: ReactNode;
}) {
  const t = useT();
  const [members, setMembers] = useState<Member[]>();
  const [failure, setFailure] = useState<string>();
  const [asked, setAsked] = useState<Asked>();
  // A change is on its way; another waits for its answer.
  const [busy, setBusy] = useState(false);
  const isOwner = role === "owner";
  // The read of the people failed, so it is offered again.
  const [unread, setUnread] = useState(false);
  const [heldTeam, setTeam] = useHeld<string>(
    { org, screen: "members", id: "team" },
    ANY,
  );
  const [ofRole, setOfRole] = useHeld<string>(
    { org, screen: "members", id: "role" },
    ANY,
  );
  // Who is to be put in a team.
  const [joining, setJoining] = useState<{ id: string; name: string }>();
  const teams = useRead(useCallback(() => core.teams(org), [core, org]));
  // Who each team holds.
  const holding = useRead(
    useCallback(
      async () =>
        teams.data &&
        Promise.all(
          teams.data.map(async (team) => ({
            value: team.id,
            label: team.name,
            members: await core.teamMembers(org, team.id),
          })),
        ),
      [core, org, teams.data],
    ),
  );
  // A team no longer listed filters nothing.
  const team =
    teams.data && !teams.data.some((one) => one.id === heldTeam)
      ? ANY
      : heldTeam;

  const read = useCallback(
    () =>
      core.members(org).then(
        (listed) => {
          setMembers(listed ?? []);
          setUnread(false);
        },
        (error) => {
          setFailure(t("members.readFailed", { reason: message(error, t) }));
          setUnread(true);
        },
      ),
    [core, org, t],
  );
  useEffect(() => {
    void read();
  }, [read]);

  // Sends one change, then reads the people again, which is what the
  // platform now holds.
  const change = (send: () => Promise<void>) => {
    setFailure(undefined);
    setBusy(true);
    send().then(
      async () => {
        setAsked(undefined);
        await read();
        setBusy(false);
      },
      async (error) => {
        setFailure(t("members.changeFailed", { reason: message(error, t) }));
        setAsked(undefined);
        await read();
        setBusy(false);
      },
    );
  };

  const send = (act: Asked) =>
    act.act === "role"
      ? core.setMemberRole(org, act.member.id, act.role)
      : act.act === "remove"
        ? core.removeMember(org, act.member.id)
        : core.transferOwnership(org, act.member.id);

  const nameOf = (member: Member) => member.name || t("members.noName");
  const failed = holding.failure ?? teams.failure;
  const roles: Choice[] = Object.entries(ROLES).map(([value, word]) => ({
    value,
    label: t(word),
  }));
  const rowOf = (member: Member): MemberRow => {
    const name = nameOf(member);
    // An admin leaves an owner to the owners.
    const mayChange = !member.you && (isOwner || member.role !== "owner");
    const actions: RowAction[] = [];
    if (teams.data?.length)
      actions.push({
        key: "team",
        label: t("members.addToTeam"),
        run: () => setJoining({ id: member.id, name }),
      });
    if (mayChange && isOwner && member.role !== "owner")
      actions.push({
        key: "transfer",
        label: t("members.transferConfirm"),
        run: () => setAsked({ member, act: "transfer" }),
      });
    if (mayChange)
      actions.push({
        key: "remove",
        label: t("members.removeConfirm"),
        destructive: true,
        run: () => setAsked({ member, act: "remove" }),
      });
    return {
      id: member.id,
      name,
      you: member.you,
      teams: holding.data?.filter((one) => one.members.includes(member.id)),
      role: member.role,
      choices: mayChange
        ? (isOwner ? ["member", "admin", "owner"] : ["member", "admin"]).map(
            (value) => ({ value, label: t(ROLES[value]) }),
          )
        : undefined,
      chooseRole: (next) => setAsked({ member, act: "role", role: next }),
      actions,
    };
  };

  return (
    <InSettings>
      <MembersSettings
        members={members?.map(rowOf)}
        roles={roles}
        teams={holding.data}
        team={holding.data ? team : ANY}
        chooseTeam={setTeam}
        role={ofRole}
        chooseRole={setOfRole}
        busy={busy}
        invite={action}
        failure={
          failure ??
          (failed ? t("members.readFailed", { reason: failed }) : undefined)
        }
        retry={
          unread
            ? () => {
                setFailure(undefined);
                void read();
              }
            : undefined
        }
        invitations={invitations}
      />
      {joining && (
        <JoinTeam
          core={core}
          org={org}
          who={joining}
          teams={teams.data ?? []}
          close={() => setJoining(undefined)}
          joined={() => {
            setJoining(undefined);
            holding.refresh();
          }}
        />
      )}
      {asked && (
        <AlertDialog
          open
          onOpenChange={(open) => !open && !busy && setAsked(undefined)}
        >
          <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
            <AlertDialogTitle className="text-xl font-bold">
              {t(WORDS[asked.act].title, { name: nameOf(asked.member) })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t(WORDS[asked.act].ask, {
                name: nameOf(asked.member),
                role: asked.act === "role" ? t(ROLES[asked.role]) : "",
              })}
            </AlertDialogDescription>
            <div className="flex justify-end gap-2">
              <Button
                variant="outline"
                disabled={busy}
                onClick={() => setAsked(undefined)}
              >
                {t("members.cancel")}
              </Button>
              <Button
                variant={asked.act === "role" ? "default" : "destructive"}
                disabled={busy}
                onClick={() => change(() => send(asked))}
              >
                {t(WORDS[asked.act].confirm)}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </InSettings>
  );
}

// Puts a member or a bot in one of the organization's teams.
function JoinTeam({
  core,
  org,
  who,
  teams,
  close,
  joined,
}: {
  core: Pick<Core, "addTeamMember">;
  org: string;
  who: { id: string; name: string };
  teams: readonly Team[];
  close: () => void;
  joined: () => void;
}) {
  const t = useT();
  const [to, setTo] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const add = () => {
    setBusy(true);
    setProblem(undefined);
    core.addTeamMember(org, to, who.id).then(joined, (error: unknown) => {
      setProblem(t("members.changeFailed", { reason: message(error, t) }));
      setBusy(false);
    });
  };
  return (
    <Dialog open onOpenChange={(open) => !open && !busy && close()}>
      <DialogContent aria-describedby={undefined} className="gap-4 p-6">
        <DialogTitle className="text-xl font-bold">
          {t("members.addTitle", { name: who.name })}
        </DialogTitle>
        {problem && (
          <p role="alert" className="text-xs text-danger">
            {problem}
          </p>
        )}
        <div className="flex items-end justify-between gap-2">
          <label className="flex flex-col gap-1 text-sm font-medium">
            {t("members.team")}
            <Select value={to} onValueChange={setTo}>
              <SelectTrigger className="w-56">
                <SelectValue />
              </SelectTrigger>
              <SelectContent position="popper">
                {teams.map((one) => (
                  <SelectItem key={one.id} value={one.id}>
                    {one.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </label>
          <Button disabled={!to || busy} onClick={add}>
            {t("members.add")}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
