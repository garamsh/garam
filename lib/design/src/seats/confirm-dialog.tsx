import { useEffect, useState } from "react";

import { Field, Pick, SeatDialog } from "./dialog";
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
  older,
  confirm,
  refuse,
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
  // Whether an older app made the application, which is given no
  // rights. A function that stays the same across draws.
  older?: () => Promise<boolean>;
  confirm: (answer: { member: string; rights: string[] }) => Promise<unknown>;
  // Refuses what was applied for.
  refuse?: () => Promise<unknown>;
  close: (done: boolean) => void;
}) {
  const { t, why } = useEnv();
  const [member, setMember] = useState("");
  const [rights, setRights] = useState<SeatRight[]>();
  const [old, setOld] = useState(false);
  const [unread, setUnread] = useState<string>();
  const [left, setLeft] = useState<ReadonlySet<string>>(new Set());
  useEffect(() => {
    let gone = false;
    const answer = async () => {
      if (await older?.()) return { old: true, list: [] };
      return { old: false, list: await read() };
    };
    answer().then(
      ({ old, list }) => {
        if (gone) return;
        setOld(old);
        setRights(list);
      },
      (error: unknown) => !gone && setUnread(why(error)),
    );
    return () => {
      gone = true;
    };
  }, [read, older, why]);
  return (
    <SeatDialog
      title={title}
      action={action}
      // Nothing is confirmed that was not shown.
      complete={rights !== undefined && (!members || member !== "")}
      run={() => confirm({ member, rights: confirmed(rights ?? [], left) })}
      refuse={refuse}
      close={close}
    >
      {members && (
        <Field label={t("seat.confirm.member")}>
          <Pick
            label={t("seat.confirm.member")}
            value={member}
            choose={setMember}
            placeholder={t("seat.confirm.choose")}
            options={members}
          />
        </Field>
      )}
      {terms && <Terms terms={terms} />}
      {unread && (
        <p role="alert" className="text-xs text-danger">
          {t("seat.failed", { reason: unread })}
        </p>
      )}
      {old && (
        <p className="text-sm text-muted-foreground">
          {t("seat.approve.older")}
        </p>
      )}
      {rights && !old && (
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
