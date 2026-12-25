import type { SkillTarget, Named } from "./port";
import { useEnv } from "./env";

// How many teams a skill may name.
const MOST = 20;

// Whether a choice of who gets a skill names someone. No team does
// where there are others the caller may not read.
export const chosen = (target: SkillTarget | undefined): boolean =>
  !!target && (!!target.all || !!target.teams?.length || !!target.others);

// Who gets a skill, in one line. A team that was deleted is not named.
export function useTargetWords(teams: readonly Named[] | undefined) {
  const { t } = useEnv();
  const name = (id: string) =>
    teams?.find((team) => team.id === id)?.name ?? t("skills.unknownTeam");
  const words = (target: SkillTarget | undefined) => {
    if (!target) return t("skills.unused");
    if (target.all) return t("skills.all");
    const named = (target.teams ?? []).map(name);
    if (target.others) named.push(t("skills.otherTeams"));
    return named.join(", ") || t("skills.noTeam");
  };
  return { words, name };
}

// Every bot, or the teams picked.
export function TargetPicker({
  value,
  choose,
  teams,
}: {
  value: SkillTarget | undefined;
  choose: (value: SkillTarget) => void;
  teams: readonly Named[];
}) {
  const { t } = useEnv();
  const picked = value?.teams ?? [];
  const others = value?.others;
  const radio = (label: string, checked: boolean, pick: () => void) => (
    <label className="flex min-h-10 items-center gap-3 text-sm">
      <input
        type="radio"
        name="skill-target"
        className="size-4 shrink-0 accent-primary"
        checked={checked}
        onChange={pick}
      />
      {label}
    </label>
  );
  return (
    <fieldset className="flex flex-col gap-1">
      <legend className="text-sm font-medium">{t("skills.who")}</legend>
      {radio(t("skills.who.allBots"), !!value?.all, () =>
        choose({ all: true }),
      )}
      {radio(t("skills.who.teams"), !!value && !value.all, () =>
        choose({ teams: [] }),
      )}
      {value && !value.all && (
        <ul className="max-h-48 divide-y overflow-y-auto rounded-xl border bg-card">
          {teams.map((team) => {
            const on = picked.includes(team.id);
            return (
              <li key={team.id}>
                <label className="flex min-h-10 items-center gap-3 px-3 py-2 text-sm has-disabled:text-muted-foreground">
                  <input
                    type="checkbox"
                    className="size-4 shrink-0 accent-primary"
                    checked={on}
                    disabled={!on && picked.length >= MOST}
                    onChange={() =>
                      choose({
                        others,
                        teams: on
                          ? picked.filter((id) => id !== team.id)
                          : [...picked, team.id],
                      })
                    }
                  />
                  <span className="min-w-0 wrap-anywhere">{team.name}</span>
                </label>
              </li>
            );
          })}
        </ul>
      )}
    </fieldset>
  );
}

// What a change sends of a choice: `others` is the server's to keep.
export const sent = (target: SkillTarget): SkillTarget =>
  target.all ? { all: true } : { teams: target.teams ?? [] };
