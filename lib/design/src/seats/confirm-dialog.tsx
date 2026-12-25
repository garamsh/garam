import { useEffect, useState } from "react";

import { Field, SeatDialog, SELECT } from "./dialog";
import { useEnv } from "./env";
import type { Choice, SeatRight, SeatTerms } from "./model";
import { confirmed, RightsList } from "./rights";
import { Terms } from "./terms";

// The administrator's yes: asking a member for a seat, or approving
// their application. Both show what goes to the bot, to be given as it
// is or less.
export function ConfirmSeatDialog({
  title,
  action,
  members,
  terms,
  read,
  confirm,
  close,
}: {
  title: string;
  action: string;
  // Who may be asked. Absent for an application, which names its
  // member.
  members?: Choice[];
  // What was applied for, read before it is approved.
  terms?: SeatTerms;
  // What the next bot of the seat may be given. A function that stays
  // the same across draws.
  read: () => Promise<SeatRight[]>;
  confirm: (answer: { member: string; rights: string[] }) => Promise<unknown>;
  close: (done: boolean) => void;
}) {
  const { t, why } = useEnv();
  const [member, setMember] = useState("");
  const [rights, setRights] = useState<SeatRight[]>();
  const [unread, setUnread] = useState<string>();
  const [left, setLeft] = useState<ReadonlySet<string>>(new Set());
  useEffect(() => {
    let gone = false;
    read().then(
      (list) => !gone && setRights(list),
      (error: unknown) => !gone && setUnread(why(error)),
    );
    return () => {
      gone = true;
    };
  }, [read, why]);
  return (
    <SeatDialog
      title={title}
      action={action}
      // Nothing is confirmed that was not shown.
      complete={rights !== undefined && (!members || member !== "")}
      run={() => confirm({ member, rights: confirmed(rights ?? [], left) })}
      close={close}
    >
      {members && (
        <Field label={t("seat.confirm.member")}>
          <select
            value={member}
            onChange={(event) => setMember(event.target.value)}
            className={SELECT}
          >
            <option value="">{t("seat.confirm.choose")}</option>
            {members.map((one) => (
              <option key={one.id} value={one.id}>
                {one.name}
              </option>
            ))}
          </select>
        </Field>
      )}
      {terms && <Terms terms={terms} />}
      {unread && (
        <p role="alert" className="text-xs text-danger">
          {t("seat.failed", { reason: unread })}
        </p>
      )}
      {rights && (
        <RightsList
          rights={rights}
          left={left}
          toggle={(id) => {
            const next = new Set(left);
            if (!next.delete(id)) next.add(id);
            setLeft(next);
          }}
        />
      )}
    </SeatDialog>
  );
}
