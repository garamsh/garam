import { Button } from "@garam/design/ui/button";
import { useCallback, useEffect, useState } from "react";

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

// The organization's people with their roles, for an owner or an admin
// (ADR-0241). An owner changes any role, removes anyone and hands
// ownership over; an admin changes members and admins only. The
// platform refuses the rest and the last owner's going.
export function Members({
  core,
  org,
  role,
}: {
  core: Pick<
    Core,
    "members" | "setMemberRole" | "removeMember" | "transferOwnership"
  >;
  org: string;
  // What the signed-in account is to the organization.
  role: string;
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

  return (
    <section aria-label={t("settings.members")} className="flex flex-col gap-3">
      <h1 className="pt-2 text-2xl font-bold tracking-tight">
        {t("settings.members")}
      </h1>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {members && (
        <ul
          aria-label={t("settings.members")}
          className="divide-y rounded-xl border bg-card"
        >
          {members.map((member) => {
            const name = member.name || t("members.noName");
            // An admin leaves an owner to the owners.
            const mayChange =
              !member.you && (isOwner || member.role !== "owner");
            const roles = isOwner
              ? ["member", "admin", "owner"]
              : ["member", "admin"];
            return (
              <li key={member.id} className="flex flex-col gap-2 px-4 py-3">
                <div className="flex flex-wrap items-center gap-3">
                  <span className="text-sm font-semibold">{name}</span>
                  {member.you && (
                    <span className="text-xs text-muted-foreground">
                      {t("members.you")}
                    </span>
                  )}
                  <span className="text-xs text-muted-foreground">
                    {t("members.since", {
                      date: new Date(member.since).toLocaleDateString(),
                    })}
                  </span>
                  <span className="ml-auto flex items-center gap-2">
                    {mayChange ? (
                      <select
                        aria-label={t("members.role", { name })}
                        value={member.role}
                        disabled={busy}
                        onChange={(event) =>
                          setAsked({
                            member,
                            act: "role",
                            role: event.target.value,
                          })
                        }
                        className="h-9 rounded-md border bg-background px-2 text-sm font-normal"
                      >
                        {roles.map((one) => (
                          <option key={one} value={one}>
                            {t(ROLES[one])}
                          </option>
                        ))}
                      </select>
                    ) : (
                      <span className="text-sm">
                        {ROLES[member.role]
                          ? t(ROLES[member.role])
                          : member.role}
                      </span>
                    )}
                    {isOwner && mayChange && member.role !== "owner" && (
                      <Button
                        variant="outline"
                        size="sm"
                        disabled={busy}
                        onClick={() => setAsked({ member, act: "transfer" })}
                      >
                        {t("members.transfer", { name })}
                      </Button>
                    )}
                    {mayChange && (
                      <Button
                        variant="outline"
                        size="sm"
                        disabled={busy}
                        onClick={() => setAsked({ member, act: "remove" })}
                      >
                        {t("members.remove", { name })}
                      </Button>
                    )}
                  </span>
                </div>
                {asked?.member.id === member.id && (
                  <div
                    role="group"
                    aria-label={t(WORDS[asked.act].title, { name })}
                    className="flex flex-col gap-2 rounded-md border bg-muted p-3 text-sm"
                  >
                    <p>
                      {t(WORDS[asked.act].ask, {
                        name,
                        role: asked.act === "role" ? t(ROLES[asked.role]) : "",
                      })}
                    </p>
                    <div className="flex justify-end gap-2">
                      <Button
                        variant="outline"
                        size="sm"
                        disabled={busy}
                        onClick={() => setAsked(undefined)}
                      >
                        {t("members.cancel")}
                      </Button>
                      <Button
                        variant={
                          asked.act === "role" ? "default" : "destructive"
                        }
                        size="sm"
                        disabled={busy}
                        onClick={() => change(() => send(asked))}
                      >
                        {t(WORDS[asked.act].confirm)}
                      </Button>
                    </div>
                  </div>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
