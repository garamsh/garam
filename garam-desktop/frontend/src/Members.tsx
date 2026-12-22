import {
  AlertDialog,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Avatar, AvatarFallback } from "@garam/design/ui/avatar";
import { Button } from "@garam/design/ui/button";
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
import type { Word } from "./messages.en";
import type { Member } from "./organization";
import type { Core } from "./place";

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
// platform refuses the rest and the last owner's going.
export function Members({
  core,
  org,
  role,
  action,
}: {
  core: Pick<
    Core,
    "members" | "setMemberRole" | "removeMember" | "transferOwnership"
  >;
  org: string;
  // What the signed-in account is to the organization.
  role: string;
  // What stands at the right of the title.
  action?: ReactNode;
}) {
  const t = useT();
  const [members, setMembers] = useState<Member[]>();
  const [failure, setFailure] = useState<string>();
  const [asked, setAsked] = useState<Asked>();
  // A change is on its way; another waits for its answer.
  const [busy, setBusy] = useState(false);
  const isOwner = role === "owner";

  const read = useCallback(
    () =>
      core.members(org).then(
        (listed) => setMembers(listed ?? []),
        (error) =>
          setFailure(t("members.readFailed", { reason: message(error) })),
      ),
    [core, org, t],
  );
  useEffect(() => {
    let current = true;
    core.members(org).then(
      (listed) => current && setMembers(listed ?? []),
      (error) =>
        current &&
        setFailure(t("members.readFailed", { reason: message(error) })),
    );
    return () => {
      current = false;
    };
  }, [core, org, t]);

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
        setFailure(t("members.changeFailed", { reason: message(error) }));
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

  return (
    <section aria-label={t("settings.members")} className="flex flex-col gap-4">
      <div className="flex items-center gap-3">
        <h1 className="screen-title">{t("settings.members")}</h1>
        <div className="ml-auto">{action}</div>
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {members && (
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
            {members.map((member) => {
              const name = nameOf(member);
              // An admin leaves an owner to the owners.
              const mayChange =
                !member.you && (isOwner || member.role !== "owner");
              const roles = isOwner
                ? ["member", "admin", "owner"]
                : ["member", "admin"];
              return (
                <TableRow key={member.id}>
                  <TableCell className="py-2!">
                    <span className="flex items-center gap-2.5">
                      <Avatar aria-hidden className="size-7">
                        <AvatarFallback className="text-caption font-medium">
                          {initials(name)}
                        </AvatarFallback>
                      </Avatar>
                      <span className="font-medium">{name}</span>
                      {member.you && (
                        <span className="text-xs text-muted-foreground">
                          {t("members.you")}
                        </span>
                      )}
                    </span>
                  </TableCell>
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
                    {mayChange && (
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
                            onSelect={() => setAsked({ member, act: "remove" })}
                          >
                            {t("members.removeConfirm")}
                          </DropdownMenuItem>
                        </DropdownMenuContent>
                      </DropdownMenu>
                    )}
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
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
