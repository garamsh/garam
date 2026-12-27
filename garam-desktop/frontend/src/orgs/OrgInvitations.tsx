import { PendingInvitations } from "@garam/design/settings/members";
import {
  AlertDialog,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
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
import { useCallback, useState } from "react";

import type { Invitation, Invited } from "../core/administration";
import { useFormat, useLanguage, useT } from "../i18n";
import { subjectParticle } from "../lib/josa";
import { InSettings } from "../settings/InSettings";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import type { Core } from "../core/place";
import { useRead } from "../lib/useRead";

// What a pending invitation is called, by the role it gives.
const AS: Record<string, Word> = {
  member: "invitations.as.member",
  admin: "invitations.as.admin",
  owner: "invitations.as.owner",
};

const ROLES: Record<string, Word> = {
  admin: "members.admin",
  member: "members.member",
};

// The button that invites a person, and the dialog it opens: an
// invitation is made with a role. Its token is a bearer secret, shown
// once, when the invitation is made (ADR-0136).
// A day by how far it is from today, on this PC's calendar.
function day(t: ReturnType<typeof useT>, at: string) {
  const start = (date: Date) =>
    new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime();
  const days = Math.round(
    (start(new Date(at)) - start(new Date())) / 86_400_000,
  );
  if (days === 0) return t("day.today");
  if (days === -1) return t("day.yesterday");
  if (days === 1) return t("day.tomorrow");
  return days < 0
    ? t("day.daysAgo", { count: -days })
    : t("day.daysLater", { count: days });
}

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
        <Button variant="outline" className="h-9 px-3.5 font-choice">
          {t("invitations.open")}
        </Button>
      </DialogTrigger>
      <DialogContent
        aria-describedby={undefined}
        className="gap-4 p-6"
        // A screen closed or covered by a key would lose the token.
        data-holds-shortcuts=""
      >
        <DialogTitle className="text-xl font-bold">
          {t("invitations.title")}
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

// The invitations to the organization nobody used, each cancelled
// while unused.
export function OrgInvitations({
  core,
  org,
}: {
  core: Pick<Core, "members" | "orgInvitations" | "revokeInvitation">;
  org: string;
}) {
  const t = useT();
  const { spoken } = useLanguage();
  const subject = (name: string) =>
    spoken === "ko" ? name + subjectParticle(name) : name;
  const { date, dateTime } = useFormat();
  // Who invited is told by name, and as a former member once they left.
  const people = useRead(useCallback(() => core.members(org), [core, org]));
  const inviter = (grn: string) => {
    if (!people.data) return undefined;
    const one = people.data.find((member) => member.id === grn);
    return one ? one.name : t("cowork.ui.formerMember");
  };
  const roleOf = (i: Invitation) => (ROLES[i.role] ? t(ROLES[i.role]) : i.role);
  const { data, failure, refresh } = useRead(
    useCallback(() => core.orgInvitations(org), [core, org]),
  );
  const [working, setWorking] = useState(false);
  const [problem, setProblem] = useState<string>();
  // The invitation waiting for its cancelling to be confirmed.
  const [asked, setAsked] = useState<Invitation>();
  const revoke = (id: string) => {
    setWorking(true);
    setProblem(undefined);
    core.revokeInvitation(org, id).then(
      () => {
        setWorking(false);
        setAsked(undefined);
        refresh();
      },
      (error: unknown) => {
        setProblem(t("requests.failed", { reason: message(error, t) }));
        setWorking(false);
        setAsked(undefined);
      },
    );
  };
  return (
    <InSettings>
      <PendingInvitations
        invitations={data?.map((i) => ({
          id: i.id,
          title: AS[i.role] ? t(AS[i.role]) : i.role,
          detail: t(
            inviter(i.createdBy) ? "invitations.row" : "invitations.rowNoBy",
            {
              // Korean marks the sender as the subject, by how the
              // name ends.
              by: subject(inviter(i.createdBy) ?? ""),
              sent: day(t, i.createdAt),
              expires: day(t, i.expiresAt),
            },
          ),
          revokeLabel: t("invitations.revokeOf", {
            role: roleOf(i),
            sent: dateTime(i.createdAt),
          }),
        }))}
        failure={
          problem ??
          (failure
            ? t("invitations.readFailed", { reason: failure })
            : undefined)
        }
        busy={working}
        revoke={(id) => setAsked(data?.find((one) => one.id === id))}
      />
      {asked && (
        <AlertDialog
          open
          onOpenChange={(open) => !open && !working && setAsked(undefined)}
        >
          <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
            <AlertDialogTitle className="text-xl font-bold">
              {t("invitations.revokeTitle")}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("invitations.revokeAsk", {
                role: roleOf(asked),
                expires: date(asked.expiresAt),
              })}
            </AlertDialogDescription>
            <div className="flex justify-end gap-2">
              <Button
                variant="outline"
                disabled={working}
                onClick={() => setAsked(undefined)}
              >
                {t("invitations.keep")}
              </Button>
              <Button
                variant="destructive"
                disabled={working}
                onClick={() => revoke(asked.id)}
              >
                {t("invitations.revoke")}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </InSettings>
  );
}
