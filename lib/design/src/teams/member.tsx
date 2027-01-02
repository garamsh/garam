import { type Action, ActionMenu } from "./actions";
import { openMore } from "./context-menu";
import { useT } from "./env";
import type { Word } from "./words";
import { Face, ROW_FACE } from "./faces";
import type { Person } from "./use-teams";

const ROLES: Record<string, Word> = {
  owner: "membership.owner",
  admin: "membership.admin",
  member: "membership.member",
};

// What someone says they do, and who they are where they say nothing.
export function useSays() {
  const t = useT();
  return (person: Person) => {
    const role = person.role && ROLES[person.role];
    return (
      person.about ||
      (person.bot
        ? [
            t("orgPeople.bot"),
            person.owner && t("team.owner", { name: person.owner }),
          ]
            .filter(Boolean)
            .join(", ")
        : role && t(role))
    );
  };
}

// A member or a bot in a list of them: who, what they are on, and the
// team they are in.
export function TeamMember({
  person,
  team,
  lead,
  actions,
}: {
  person: Person;
  team?: string;
  // Who receives the mail of the team shown.
  lead?: boolean;
  actions: Action[];
}) {
  const t = useT();
  const says = useSays()(person);
  return (
    <li
      onContextMenu={openMore}
      className="flex min-h-14 items-center gap-3 border-t px-1.5 py-2 md:gap-5 max-md:min-h-17 max-md:px-0 max-md:py-2"
    >
      <div className="flex min-w-0 flex-[1.1] items-center gap-3">
        <Face person={person} size={ROW_FACE} />
        <div className="flex min-w-0 flex-1 flex-col">
          <span className="flex min-w-0 items-center gap-2">
            <span className="truncate text-sm font-semibold">
              {person.name || person.id}
              {person.you && ` ${t("orgPeople.you")}`}
            </span>
            {lead && (
              <span className="shrink-0 rounded-sm border px-1.5 text-caption text-muted-foreground">
                {t("team.lead")}
              </span>
            )}
          </span>
          {/* A phone has no column for what they are on. */}
          {person.doing && (
            <span className="truncate text-xs text-muted-foreground md:hidden">
              {person.doing}
            </span>
          )}
          <span
            className={`truncate text-xs text-muted-foreground ${person.doing ? "max-md:hidden" : ""}`}
          >
            {says}
          </span>
        </div>
      </div>
      <span className="min-w-0 flex-[1.3] truncate text-sm max-md:hidden">
        {person.doing}
      </span>
      {/* The column stands in a list that names no team too, so what
          they are on lines up across the lists. */}
      <span
        className={`truncate text-xs text-muted-foreground max-md:max-w-24 max-md:self-start max-md:pt-1.5 md:w-27.5 ${team === undefined ? "max-md:hidden" : ""}`}
      >
        {team}
      </span>
      <ActionMenu name={person.name || person.id} actions={actions} />
    </li>
  );
}
