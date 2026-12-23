import { type Action, ActionMenu } from "./actions";
import { openMore } from "./context-menu";
import { useT } from "./env";
import type { Word } from "./words";
import { Face } from "./faces";
import type { Person } from "./use-teams";

const ROLES: Record<string, Word> = {
  owner: "membership.owner",
  admin: "membership.admin",
  member: "membership.member",
};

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
  const role = person.role && ROLES[person.role];
  return (
    <li
      onContextMenu={openMore}
      className="flex min-h-14 items-center gap-4 border-t px-2 py-2 max-md:min-h-17.25 max-md:px-0 max-md:py-2.5"
    >
      <Face person={person} size={40} />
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
          {person.bot
            ? [
                t("orgPeople.bot"),
                person.owner && t("team.owner", { name: person.owner }),
              ]
                .filter(Boolean)
                .join(", ")
            : role && t(role)}
        </span>
      </div>
      <span className="min-w-0 flex-1 truncate text-sm max-md:hidden">
        {person.doing}
      </span>
      {team !== undefined && (
        <span className="truncate text-xs text-muted-foreground max-md:max-w-24 max-md:self-start max-md:pt-1.5 md:w-28">
          {team}
        </span>
      )}
      <ActionMenu name={person.name || person.id} actions={actions} />
    </li>
  );
}
