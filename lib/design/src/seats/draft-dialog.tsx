import { type ComponentProps, type ReactNode, useState } from "react";

import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";
import { Field, SeatDialog } from "./dialog";
import { useT } from "./env";
import type { Choice, SeatTerms } from "./model";

export interface SeatDraft {
  terms: SeatTerms & { instructions: string };
  // The seat's teams, where the form asks for them.
  teams: string[];
}

// The terms of a seat written: making one, applying for one, or
// changing what its bot is told.
export function SeatDraftDialog({
  title,
  action,
  initial,
  above,
  making,
  save,
  unsure,
  close,
}: {
  title: string;
  action: string;
  // What the form starts filled with. Another value fills it anew, as
  // one read after the window opened does.
  initial?: SeatTerms;
  // What is said or chosen above the form.
  above?: ReactNode;
  // Making a seat asks for its teams too.
  making?: { teams: Choice[]; team?: string };
  save: (draft: SeatDraft) => Promise<unknown>;
  unsure?: ComponentProps<typeof SeatDialog>["unsure"];
  close: (done: boolean) => void;
}) {
  const t = useT();
  const [name, setName] = useState(initial?.name ?? "");
  const [job, setJob] = useState(initial?.job ?? "");
  const [instructions, setInstructions] = useState(initial?.instructions ?? "");
  const [filled, setFilled] = useState(initial);
  if (initial !== filled) {
    setFilled(initial);
    setName(initial?.name ?? "");
    setJob(initial?.job ?? "");
    setInstructions(initial?.instructions ?? "");
  }
  const [teams, setTeams] = useState<string[]>(
    making?.team ? [making.team] : [],
  );
  return (
    <SeatDialog
      title={title}
      action={action}
      complete={name.trim() !== "" && instructions.trim() !== ""}
      run={() =>
        save({
          terms: {
            name: name.trim(),
            job: job.trim(),
            instructions: instructions.trim(),
          },
          teams,
        })
      }
      unsure={unsure}
      close={close}
    >
      {above}
      <Field label={t("seat.draft.name")}>
        <Input
          value={name}
          maxLength={128}
          onChange={(event) => setName(event.target.value)}
          className="font-normal"
          autoFocus
        />
      </Field>
      <Field label={t("seat.draft.job")}>
        <Input
          value={job}
          maxLength={128}
          onChange={(event) => setJob(event.target.value)}
          className="font-normal"
        />
      </Field>
      <Field label={t("seat.draft.instructions")}>
        <Textarea
          value={instructions}
          maxLength={65536}
          onChange={(event) => setInstructions(event.target.value)}
          className="max-h-60 min-h-32 font-normal"
        />
      </Field>
      {making && making.teams.length > 0 && (
        <TeamsField teams={making.teams} chosen={teams} choose={setTeams} />
      )}
    </SeatDialog>
  );
}

// Which teams the seat is in.
export function TeamsField({
  teams,
  chosen,
  choose,
}: {
  teams: Choice[];
  chosen: string[];
  choose: (chosen: string[]) => void;
}) {
  const t = useT();
  return (
    <fieldset className="flex flex-col gap-1.5">
      <legend className="pb-1.5 text-sm font-medium">
        {t("seat.draft.teams")}
      </legend>
      <div className="flex max-h-32 flex-col overflow-y-auto">
        {teams.map((team) => (
          <label
            key={team.id}
            className="flex min-h-8 items-center gap-3 text-sm"
          >
            <input
              type="checkbox"
              className="size-4 shrink-0 accent-primary"
              checked={chosen.includes(team.id)}
              onChange={(event) =>
                choose(
                  event.target.checked
                    ? [...chosen, team.id]
                    : chosen.filter((one) => one !== team.id),
                )
              }
            />
            {team.name}
          </label>
        ))}
      </div>
    </fieldset>
  );
}
