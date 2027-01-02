import type { SkillTarget, Named } from "./port";
import { useEnv } from "./env";

// How many teams and bots together a skill may name.
const MOST = 50;

// Whether a choice of who gets a skill names someone. No team does
// where there are others the caller may not read.
export const chosen = (target: SkillTarget | undefined): boolean =>
  !!target &&
  (!!target.all ||
    !!target.teams?.length ||
    !!target.bots?.length ||
    !!target.others);

// Who gets a skill, in one line. A team is called deleted only where the
// teams were read and it is not among them: before that it has no name,
// and `failed` says that they could not be read.
export function useTargetWords(
  teams: readonly Named[] | undefined,
  failed: boolean,
) {
  const { t } = useEnv();
  const name = (id: string) =>
    teams?.find((team) => team.id === id)?.name ?? t("skills.unknownTeam");
  const words = (target: SkillTarget | undefined) => {
    if (!target) return t("skills.unused");
    if (target.all) return t("skills.all");
    const ids = target.teams ?? [];
    const named =
      teams || !ids.length
        ? ids.map(name)
        : failed
          ? [t("skills.teams.unread")]
          : [];
    if (!teams && ids.length && !failed) return "";
    if (target.others) named.push(t("skills.otherTeams"));
    if (target.bots?.length)
      named.push(
        t("skills.botsNamed", { count: String(target.bots.length) }),
      );
    return named.join(", ") || t("skills.noTeam");
  };
  return { words, name };
}

// Every bot, or the teams picked.
export function TargetPicker({
  value,
  choose,
  teams,
  failed,
}: {
  value: SkillTarget | undefined;
  choose: (value: SkillTarget) => void;
  // Absent until they are read.
  teams: readonly Named[] | undefined;
  failed: boolean;
}) {
  const { t } = useEnv();
  const picked = value?.teams ?? [];
  const others = value?.others;
  const bots = value?.bots;
  const named = picked.length + (bots?.length ?? 0);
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
        choose({ teams: [], bots }),
      )}
      {value && !value.all && !teams?.length && (
        <p className="text-sm text-muted-foreground">
          {t(
            teams
              ? "skills.teams.none"
              : failed
                ? "skills.teams.unread"
                : "skills.teams.reading",
          )}
        </p>
      )}
      {value && !value.all && !!teams?.length && (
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
                    disabled={!on && named >= MOST}
                    onChange={() =>
                      choose({
                        others,
                        bots,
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
  target.all
    ? { all: true }
    : { teams: target.teams ?? [], bots: target.bots ?? [] };
