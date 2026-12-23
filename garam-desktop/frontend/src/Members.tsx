import {
  AlertDialog,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { useHeld } from "@garam/design/hooks/use-held";
import { Avatar, AvatarFallback } from "@garam/design/ui/avatar";
import { Button } from "@garam/design/ui/button";
import { Badge } from "@garam/design/ui/badge";
import { Dialog, DialogContent, DialogTitle } from "@garam/design/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@garam/design/ui/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@garam/design/ui/table";
import { EllipsisIcon } from "lucide-react";
import { useCallback, useEffect, useState, type ReactNode } from "react";

import { useT } from "./i18n";
import { message } from "./message";
import { useRead } from "./useRead";
import type { Word } from "./messages.en";
import type { Member } from "./organization";
import type { Core } from "./place";
import type { Team } from "./teamCore";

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

// What the list is narrowed to by the chips over it.
const KINDS = {
  all: "members.all",
  people: "members.people",
  bots: "members.bots",
  invited: "members.invited",
} as const satisfies Record<string, Word>;

type Kind = keyof typeof KINDS;

// The value of a filter that narrows nothing.
const ANY = "any";

// The first letters of two words, or of the one word there is.
const initials = (name: string) => {
  const words = name.trim().split(/\s+/);
  return (
    words.length > 1 ? words[0][0] + words[1][0] : words[0].slice(0, 2)
  ).toUpperCase();
};

// The organization's people with their roles, for an owner or an admin
// (ADR-0241). An owner changes any role, removes anyone and hands
// ownership over; an admin changes members and admins only. The
// platform refuses the rest and the last owner's going. The bots its
// teams may hold are listed with the people.
export function Members({
  core,
  org,
  role,
  action,
  invited,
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
    | "teamBots"
    | "addTeamMember"
  >;
  org: string;
  // What the signed-in account is to the organization.
  role: string;
  // What stands at the right of the title.
  action?: ReactNode;
  // How many invitations wait, and the list of them.
  invited?: number;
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
  const [kind, setKind] = useHeld<Kind>(
    { org, screen: "members", id: "kind" },
    "all",
  );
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
  const bots = useRead(useCallback(() => core.teamBots(org), [core, org]));
  // A team no longer listed filters nothing.
  const team =
    teams.data && !teams.data.some((one) => one.id === heldTeam)
      ? ANY
      : heldTeam;
  // Who the team chosen holds.
  const held = useRead(
    useCallback(
      async () =>
        team === ANY
          ? undefined
          : { team, members: await core.teamMembers(org, team) },
      [core, org, team],
    ),
  );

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
  const inTeam = (id: string) =>
    team === ANY ||
    (held.data?.team === team && held.data.members.includes(id));
  const people = (members ?? []).filter(
    (member) =>
      (kind === "all" || kind === "people") &&
      (ofRole === ANY || member.role === ofRole) &&
      inTeam(member.id),
  );
  // A bot has no role, so a role chosen leaves it out.
  const shownBots = (bots.data ?? []).filter(
    (bot) =>
      (kind === "all" || kind === "bots") && ofRole === ANY && inTeam(bot.id),
  );
  const count: Record<Kind, number | undefined> = {
    all: members && bots.data && members.length + bots.data.length,
    people: members?.length,
    bots: bots.data?.length,
    invited,
  };
  const failed = held.failure ?? teams.failure ?? bots.failure;
  const joinTeam = (who: { id: string; name: string }) =>
    !!teams.data?.length && (
      <DropdownMenuItem onSelect={() => setJoining(who)}>
        {t("members.addToTeam")}
      </DropdownMenuItem>
    );
  const menu = (name: string, items: ReactNode) => (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size="icon-sm"
          disabled={busy}
          aria-label={t("members.more", { name })}
        >
          <EllipsisIcon aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-max">
        {items}
      </DropdownMenuContent>
    </DropdownMenu>
  );
  const nameCell = (name: string, note?: ReactNode) => (
    <TableCell className="max-w-0 py-2!">
      <span className="flex items-center gap-2.5">
        <Avatar aria-hidden className="size-7">
          <AvatarFallback className="text-caption font-medium">
            {initials(name)}
          </AvatarFallback>
        </Avatar>
        <span className="min-w-0 truncate font-medium" title={name}>
          {name}
        </span>
        {note}
      </span>
    </TableCell>
  );
  const filter = (
    label: string,
    value: string,
    choose: (value: string) => void,
    options: [string, string][],
  ) => (
    <label className="flex items-center gap-2 text-sm text-muted-foreground">
      {label}
      <Select value={value} onValueChange={choose}>
        <SelectTrigger size="sm" className="w-36 text-foreground">
          <SelectValue />
        </SelectTrigger>
        <SelectContent position="popper">
          <SelectItem value={ANY}>{t("members.any")}</SelectItem>
          {options.map(([option, words]) => (
            <SelectItem key={option} value={option}>
              {words}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </label>
  );

  return (
    <section aria-label={t("settings.members")} className="flex flex-col gap-4">
      <div className="flex items-center gap-3">
        <h1 className="screen-title">{t("settings.members")}</h1>
        <div className="ml-auto">{action}</div>
      </div>
      {(failure || failed) && (
        <div className="flex items-center gap-2">
          <p role="alert" className="text-xs text-danger">
            {failure ?? t("members.readFailed", { reason: failed ?? "" })}
          </p>
          {unread && (
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                setFailure(undefined);
                void read();
              }}
            >
              {t("members.retry")}
            </Button>
          )}
        </div>
      )}
      <div
        role="group"
        aria-label={t("members.kinds")}
        className="flex flex-wrap gap-2"
      >
        {(Object.keys(KINDS) as Kind[]).map((one) => (
          <Button
            key={one}
            size="sm"
            variant="ghost"
            className={
              kind === one
                ? "rounded-full bg-foreground text-background hover:bg-foreground/85 hover:text-background dark:hover:bg-foreground/85"
                : "rounded-full border-border"
            }
            aria-pressed={kind === one}
            onClick={() => setKind(one)}
          >
            {t(KINDS[one])}
            {count[one] !== undefined && (
              <span className="opacity-70">{count[one]}</span>
            )}
          </Button>
        ))}
      </div>
      {kind !== "invited" && (
        <div className="flex flex-wrap gap-4">
          {!!teams.data?.length &&
            filter(
              t("members.team"),
              team,
              setTeam,
              teams.data.map((one) => [one.id, one.name]),
            )}
          {filter(
            t("members.roleColumn"),
            ofRole,
            setOfRole,
            Object.entries(ROLES).map(([value, word]) => [value, t(word)]),
          )}
        </div>
      )}
      {members && kind !== "invited" && (
        <Table aria-label={t("settings.members")}>
          <TableHeader>
            <TableRow>
              <TableHead className="text-muted-foreground">
                {t("members.nameColumn")}
              </TableHead>
              <TableHead className="w-2/5 text-muted-foreground">
                {t("members.roleColumn")}
              </TableHead>
              <TableHead className="w-14">
                <span className="sr-only">{t("members.actions")}</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {people.map((member) => {
              const name = nameOf(member);
              // An admin leaves an owner to the owners.
              const mayChange =
                !member.you && (isOwner || member.role !== "owner");
              const roles = isOwner
                ? ["member", "admin", "owner"]
                : ["member", "admin"];
              return (
                <TableRow key={member.id}>
                  {nameCell(
                    name,
                    member.you && (
                      <span className="text-xs text-muted-foreground">
                        {t("members.you")}
                      </span>
                    ),
                  )}
                  <TableCell className="py-2!">
                    {mayChange ? (
                      <Select
                        value={member.role}
                        disabled={busy}
                        onValueChange={(role) =>
                          setAsked({ member, act: "role", role })
                        }
                      >
                        <SelectTrigger
                          size="sm"
                          aria-label={t("members.role", { name })}
                          className="w-28"
                        >
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent position="popper">
                          {roles.map((one) => (
                            <SelectItem key={one} value={one}>
                              {t(ROLES[one])}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    ) : ROLES[member.role] ? (
                      t(ROLES[member.role])
                    ) : (
                      member.role
                    )}
                  </TableCell>
                  <TableCell className="py-2!">
                    {(mayChange || !!teams.data?.length) &&
                      menu(
                        name,
                        <>
                          {joinTeam({ id: member.id, name })}
                          {mayChange && (
                            <>
                              {isOwner && member.role !== "owner" && (
                                <DropdownMenuItem
                                  onSelect={() =>
                                    setAsked({ member, act: "transfer" })
                                  }
                                >
                                  {t("members.transferConfirm")}
                                </DropdownMenuItem>
                              )}
                              <DropdownMenuItem
                                variant="destructive"
                                onSelect={() =>
                                  setAsked({ member, act: "remove" })
                                }
                              >
                                {t("members.removeConfirm")}
                              </DropdownMenuItem>
                            </>
                          )}
                        </>,
                      )}
                  </TableCell>
                </TableRow>
              );
            })}
            {shownBots.map((bot) => (
              <TableRow key={bot.id}>
                {nameCell(
                  bot.name,
                  <Badge variant="outline">{t("members.bot")}</Badge>,
                )}
                <TableCell className="py-2! text-muted-foreground">—</TableCell>
                <TableCell className="py-2!">
                  {!!teams.data?.length && menu(bot.name, joinTeam(bot))}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {kind !== "invited" && members && !people.length && !shownBots.length && (
        <p className="text-sm text-muted-foreground">{t("members.none")}</p>
      )}
      {invitations && (
        <div hidden={kind !== "all" && kind !== "invited"}>{invitations}</div>
      )}
      {joining && (
        <JoinTeam
          core={core}
          org={org}
          who={joining}
          teams={teams.data ?? []}
          close={() => setJoining(undefined)}
          joined={() => {
            setJoining(undefined);
            held.refresh();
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
    </section>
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
