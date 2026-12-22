import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogTitle,
  DialogTrigger,
} from "@garam/design/ui/dialog";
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
import { UserPlusIcon } from "lucide-react";
import { useCallback, useState } from "react";

import type { Invited } from "./administration";
import { useFormat, useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import type { Core } from "./place";
import { useRead } from "./useRead";

const ROLES: Record<string, Word> = {
  admin: "members.admin",
  member: "members.member",
};

// The button that invites a person, and the dialog it opens: an
// invitation is made with a role. Its token is a bearer secret, shown
// once, when the invitation is made (ADR-0136).
export function InviteMember({
  core,
  org,
  made,
}: {
  core: Pick<Core, "invite">;
  org: string;
  // Called once an invitation is made.
  made: () => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [role, setRole] = useState("member");
  const [invited, setInvited] = useState<Invited>();
  const [working, setWorking] = useState(false);
  const [problem, setProblem] = useState<string>();
  const invite = () => {
    setWorking(true);
    setProblem(undefined);
    core.invite(org, role).then(
      (answer) => {
        setInvited(answer);
        setWorking(false);
        made();
      },
      (error: unknown) => {
        setProblem(t("requests.failed", { reason: message(error, t) }));
        setWorking(false);
      },
    );
  };
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        // A dialog closed while the call runs would lose the token.
        if (working) return;
        setOpen(next);
        if (next) return;
        setInvited(undefined);
        setProblem(undefined);
      }}
    >
      <DialogTrigger asChild>
        <Button>
          <UserPlusIcon aria-hidden />
          {t("invitations.open")}
        </Button>
      </DialogTrigger>
      <DialogContent aria-describedby={undefined} className="gap-4 p-6">
        <DialogTitle className="text-xl font-bold">
          {t("invitations.open")}
        </DialogTitle>
        {problem && (
          <p role="alert" className="text-xs text-danger">
            {problem}
          </p>
        )}
        {invited ? (
          <div className="flex flex-col gap-2 text-sm">
            <p>{t("invitations.made")}</p>
            <code className="select-all break-all">{invited.token}</code>
            <Button
              variant="outline"
              size="sm"
              className="self-start"
              onClick={() => void navigator.clipboard?.writeText(invited.token)}
            >
              {t("invitations.copy")}
            </Button>
          </div>
        ) : (
          <div className="flex items-end justify-between gap-2">
            <label className="flex flex-col gap-1 text-sm font-medium">
              {t("invitations.role")}
              <Select value={role} onValueChange={setRole}>
                <SelectTrigger className="w-40">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent position="popper">
                  {Object.entries(ROLES).map(([value, word]) => (
                    <SelectItem key={value} value={value}>
                      {t(word)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </label>
            <Button disabled={working} onClick={invite}>
              {t("invitations.create")}
            </Button>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}

// The invitations to the organization nobody used, each revoked while
// unused.
export function OrgInvitations({
  core,
  org,
}: {
  core: Pick<Core, "orgInvitations" | "revokeInvitation">;
  org: string;
}) {
  const t = useT();
  const { date } = useFormat();
  const { data, failure, refresh } = useRead(
    useCallback(() => core.orgInvitations(org), [core, org]),
  );
  const [working, setWorking] = useState(false);
  const [problem, setProblem] = useState<string>();
  const revoke = (id: string) => {
    setWorking(true);
    setProblem(undefined);
    core.revokeInvitation(org, id).then(
      () => {
        setWorking(false);
        refresh();
      },
      (error: unknown) => {
        setProblem(t("requests.failed", { reason: message(error, t) }));
        setWorking(false);
      },
    );
  };
  return (
    <section
      aria-label={t("invitations.title")}
      className="flex flex-col gap-3 pt-2"
    >
      <h2 className="text-base font-semibold">{t("invitations.title")}</h2>
      {(failure || problem) && (
        <p role="alert" className="text-xs text-danger">
          {problem ?? t("invitations.readFailed", { reason: failure ?? "" })}
        </p>
      )}
      {data && !data.length && (
        <p className="text-sm text-muted-foreground">{t("invitations.none")}</p>
      )}
      {!!data?.length && (
        <Table aria-label={t("invitations.title")}>
          <TableHeader>
            <TableRow>
              <TableHead className="text-muted-foreground">
                {t("members.roleColumn")}
              </TableHead>
              <TableHead className="w-2/5 text-muted-foreground">
                {t("invitations.expires")}
              </TableHead>
              <TableHead className="w-24">
                <span className="sr-only">{t("members.actions")}</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {data.map((i) => (
              <TableRow key={i.id}>
                <TableCell className="py-2!">
                  {ROLES[i.role] ? t(ROLES[i.role]) : i.role}
                </TableCell>
                <TableCell className="py-2!">{date(i.expiresAt)}</TableCell>
                <TableCell className="py-2! text-right">
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={working}
                    onClick={() => revoke(i.id)}
                  >
                    {t("invitations.revoke")}
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </section>
  );
}
