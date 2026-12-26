import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { Button } from "../ui/button";
import { particles } from "../cowork/errand/josa";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "../ui/dialog";
import { Textarea } from "../ui/textarea";
import { ConfirmSeatDialog } from "./confirm-dialog";
import { Field, SeatDialog } from "./dialog";
import { type SeatDraft, SeatDraftDialog, TeamsField } from "./draft-dialog";
import { EndSeatDialog } from "./end-dialog";
import { useEnv, useT } from "./env";
import type { Choice, SeatTerms } from "./model";
import type { Seat, SeatsPort } from "./port";
import { Terms } from "./terms";

export type SeatStepOf =
  | { kind: "create"; team?: string }
  // A seat the caller writes the terms of and applies for.
  | { kind: "applyNew" }
  | {
      kind:
        | "view"
        | "mail"
        | "terms"
        | "ask"
        | "teams"
        | "apply"
        | "withdraw"
        | "takeBack"
        | "approve"
        | "refuse"
        | "remove"
        | "delete";
      seat: Seat;
    };

// Read once for as long as the window stands.
function useOnce<T>(read: () => Promise<T>) {
  const { why } = useEnv();
  const [data, setData] = useState<T>();
  const [failure, setFailure] = useState<string>();
  useEffect(() => {
    let gone = false;
    read().then(
      (value) => !gone && setData(value),
      (error: unknown) => !gone && setFailure(why(error)),
    );
    return () => {
      gone = true;
    };
  }, [read, why]);
  return { data, failure };
}

function Unread({ failure }: { failure?: string }) {
  const t = useT();
  return failure ? (
    <p role="alert" className="text-xs text-danger">
      {t("seat.failed", { reason: failure })}
    </p>
  ) : null;
}

// The window of one step of a seat's, which a screen opens and closes.
export function SeatStep({
  port,
  org,
  step,
  close,
  teamsFailed,
}: {
  port: SeatsPort;
  org: string;
  step: SeatStepOf;
  close: (done: boolean) => void;
  // A seat was made and its teams' rights were not all added. It may
  // be told after the window was closed.
  teamsFailed: (name: string) => void;
}) {
  if (step.kind === "create")
    return (
      <Create
        port={port}
        org={org}
        team={step.team}
        close={close}
        teamsFailed={teamsFailed}
      />
    );
  if (step.kind === "applyNew")
    return <ApplyNew port={port} org={org} close={close} />;
  const Of = {
    view: View,
    mail: Mail,
    terms: ChangeTerms,
    ask: Ask,
    teams: Teams,
    apply: Apply,
    withdraw: Withdraw,
    takeBack: TakeBack,
    approve: Approve,
    refuse: Refuse,
    remove: Remove,
    delete: Delete,
  }[step.kind];
  return <Of port={port} org={org} seat={step.seat} close={close} />;
}

interface Of {
  port: SeatsPort;
  org: string;
  seat: Seat;
  close: (done: boolean) => void;
}

function Create({
  port,
  org,
  team,
  close,
  teamsFailed,
}: Omit<Of, "seat"> & {
  team?: string;
  teamsFailed: (name: string) => void;
}) {
  const t = useT();
  const read = useCallback(() => port.teams(org), [port, org]);
  const { data, failure } = useOnce<Choice[]>(read);
  // What was sent, and the seats there were before it.
  const sent = useRef<{ draft: SeatDraft; before: Set<string> }>(null);
  const made = async () => {
    const { draft, before } = sent.current!;
    const seats = await port.seats(org);
    const there = seats.some(
      (one) => !before.has(one.id) && one.name === draft.terms.name,
    );
    // Its teams' rights are added after it is made, so an unanswered
    // making added none.
    if (there && draft.teams.length > 0) teamsFailed(draft.terms.name);
    return there;
  };
  // The form starts with the team it was opened from, so it waits for
  // the teams; ones that cannot be read leave the choice out.
  if (!data && !failure) return null;
  return (
    <SeatDraftDialog
      title={t("seat.create.title")}
      action={t("seat.add")}
      making={{ teams: data ?? [], team }}
      save={async (draft) => {
        if (port.unanswered) {
          const seats = await port.seats(org);
          sent.current = { draft, before: new Set(seats.map((one) => one.id)) };
        }
        const answer = await port.create(org, draft);
        if (answer.teamsFailed) teamsFailed(draft.terms.name);
      }}
      unsure={(error) => (port.unanswered?.(error) ? made : undefined)}
      close={close}
    />
  );
}

// What a screen says where a seat was made short of its teams' rights.
export function TeamsFailed({
  name,
  close,
}: {
  name: string;
  close: () => void;
}) {
  const t = useT();
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent className="gap-4 p-6 sm:max-w-lg">
        <DialogTitle className="text-xl font-bold break-words">
          {name}
        </DialogTitle>
        <DialogDescription role="alert" className="text-sm text-foreground">
          {t("seat.teams.failed", { name })}
        </DialogDescription>
        <div className="flex justify-end">
          <Button onClick={close}>{t("seat.teams.ok")}</Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

function ApplyNew({ port, org, close }: Omit<Of, "seat">) {
  const t = useT();
  return (
    <SeatDraftDialog
      title={t("seat.apply.new")}
      action={t("seat.apply")}
      save={(draft) => port.apply(org, { terms: draft.terms })}
      close={close}
    />
  );
}

function useTerms({ port, org, seat }: Of) {
  const read = useCallback(
    () => port.terms(org, seat.id),
    [port, org, seat.id],
  );
  return useOnce<SeatTerms>(read);
}

function View(props: Of) {
  const { data, failure } = useTerms(props);
  return (
    <Dialog open onOpenChange={(open) => !open && props.close(false)}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] gap-4 overflow-y-auto p-6 sm:max-w-lg">
        <DialogTitle className="text-xl font-bold break-words">
          {props.seat.name}
        </DialogTitle>
        <DialogDescription className="sr-only">
          {props.seat.name}
        </DialogDescription>
        {data && <Terms terms={data} />}
        <Unread failure={failure} />
      </DialogContent>
    </Dialog>
  );
}

function Mail({ port, org, seat, close }: Of) {
  const t = useT();
  const [body, setBody] = useState("");
  return (
    <SeatDialog
      title={t("seat.mail.title", { name: seat.bot?.name ?? seat.name })}
      action={t("seat.mail.send")}
      complete={body.trim() !== ""}
      run={() => port.mail(org, seat.id, body.trim())}
      close={close}
    >
      <Field label={t("seat.mail.body")}>
        <Textarea
          value={body}
          onChange={(event) => setBody(event.target.value)}
          rows={6}
        />
      </Field>
    </SeatDialog>
  );
}

function ChangeTerms(props: Of) {
  const t = useT();
  const { port, org, seat, close } = props;
  const { data, failure } = useTerms(props);
  // Instructions that were not read are not written over.
  if (!data)
    return failure ? (
      <SeatDialog
        title={seat.name}
        action={t("seat.terms")}
        complete={false}
        run={() => Promise.resolve()}
        close={close}
      >
        <Unread failure={failure} />
      </SeatDialog>
    ) : null;
  return (
    <SeatDraftDialog
      title={t("seat.terms")}
      action={t("seat.terms")}
      initial={data}
      save={(draft) =>
        port.changeTerms(org, seat.id, seat.version, draft.terms)
      }
      close={close}
    />
  );
}

function Ask({ port, org, seat, close }: Of) {
  const t = useT();
  const read = useCallback(
    () => port.rights(org, seat.id),
    [port, org, seat.id],
  );
  const members = useCallback(() => port.members(org), [port, org]);
  const { data, failure } = useOnce<Choice[]>(members);
  return (
    <>
      <ConfirmSeatDialog
        title={t("seat.ask.title", { name: seat.name })}
        action={t("seat.ask")}
        members={data ?? []}
        read={read}
        confirm={({ member, rights }) =>
          port.ask(org, seat.id, member, seat.version, rights)
        }
        close={close}
      />
      <Unread failure={failure} />
    </>
  );
}

function Teams({ port, org, seat, close }: Of) {
  const t = useT();
  const read = useCallback(() => port.teams(org), [port, org]);
  const { data, failure } = useOnce<Choice[]>(read);
  const [teams, setTeams] = useState(seat.teams);
  return (
    <SeatDialog
      title={seat.name}
      action={t("seat.teams")}
      complete={data !== undefined}
      run={() => port.setTeams(org, seat.id, teams)}
      close={close}
    >
      {data && <TeamsField teams={data} chosen={teams} choose={setTeams} />}
      {/* The seat moves and the bot does not (decision 11). */}
      {seat.state === "filled" && (
        <p className="text-xs text-muted-foreground">
          {t("seat.teams.botStays")}
        </p>
      )}
      <Unread failure={failure} />
    </SeatDialog>
  );
}

function Apply(props: Of) {
  const t = useT();
  const { port, org, seat, close } = props;
  const { data, failure } = useTerms(props);
  return (
    <SeatDialog
      title={t("seat.apply.title", { name: seat.name })}
      action={t("seat.apply")}
      // What is applied for was read.
      complete={data !== undefined}
      run={() => port.apply(org, { seat: seat.id, version: seat.version })}
      close={close}
    >
      {data && <Terms terms={data} />}
      <Unread failure={failure} />
    </SeatDialog>
  );
}

function Withdraw({ port, org, seat, close }: Of) {
  const t = useT();
  const request = seat.request!;
  return (
    <Plain
      title={t("seat.withdraw.title", { name: seat.name })}
      action={t("seat.withdraw")}
      run={() => port.withdraw(org, request.id, request.version)}
      close={close}
    />
  );
}

function Approve(props: Of) {
  const t = useT();
  const { port, org, seat, close } = props;
  const read = useCallback(
    () => port.rights(org, seat.id),
    [port, org, seat.id],
  );
  const older = useMemo(() => {
    const ask = port.olderApp;
    return ask && (() => ask(org, seat));
  }, [port, org, seat]);
  const { data, failure } = useTerms(props);
  const request = seat.request!;
  // What is approved was read, so the window waits for the text.
  if (!data && !failure) return null;
  return (
    <ConfirmSeatDialog
      title={t("seat.approve.title", { member: request.member })}
      action={t("seat.approve")}
      terms={data}
      read={read}
      older={older}
      confirm={({ rights }) =>
        data
          ? port.approve(org, request.id, request.version, rights)
          : Promise.reject(new Error(failure))
      }
      refuse={() => port.refuse(org, request.id, request.version)}
      close={close}
    />
  );
}

function Plain({
  title,
  action,
  run,
  close,
}: {
  title: string;
  action: string;
  run: () => Promise<unknown>;
  close: (done: boolean) => void;
}) {
  return (
    <SeatDialog
      title={title}
      action={action}
      destroys
      complete
      run={run}
      close={close}
    >
      {null}
    </SeatDialog>
  );
}

function TakeBack({ port, org, seat, close }: Of) {
  const t = useT();
  const request = seat.request!;
  return (
    <Plain
      title={t("seat.takeBack.title", { member: request.member })}
      action={t("seat.takeBack")}
      run={() => port.takeBack(org, request.id, request.version)}
      close={close}
    />
  );
}

function Refuse({ port, org, seat, close }: Of) {
  const t = useT();
  const request = seat.request!;
  return (
    <Plain
      title={t("seat.refuse.title", { member: request.member })}
      action={t("seat.refuse")}
      run={() => port.refuse(org, request.id, request.version)}
      close={close}
    />
  );
}

function Remove({ port, org, seat, close }: Of) {
  const t = useT();
  const bot = seat.bot!;
  return (
    <EndSeatDialog
      title={t("seat.remove.title", {
        bot: bot.name,
        eul: particles(bot.name).eul,
      })}
      action={t("seat.remove")}
      waiting={seat.waiting}
      run={() => port.removeBot(org, seat.id, bot.grn)}
      close={close}
    />
  );
}

function Delete({ port, org, seat, close }: Of) {
  const t = useT();
  return (
    <EndSeatDialog
      title={t("seat.delete.title", { name: seat.name })}
      action={t("seat.delete")}
      deletes
      bot={seat.bot?.name}
      waiting={seat.waiting}
      run={() => port.deleteSeat(org, seat.id, seat.version, seat.bot?.grn)}
      close={close}
    />
  );
}
