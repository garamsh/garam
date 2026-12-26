import { useT } from "./i18n";
import { Mark } from "./OrgFilter";

// Whose a chat is: an organization and the teams the bot is in there,
// or the person's own where no organization is named.
export interface Whose {
  org?: { id: string; name: string };
  teams?: string[];
  moreTeams?: number;
}

// The line under a chat's name: the organization's mark, then its name
// with the first team and how many more.
export function ChatWhose({
  whose: { org, teams = [], moreTeams = 0 },
  doing,
}: {
  whose: Whose;
  // What the bot does now, said in place of the words after the mark.
  doing?: string;
}) {
  const t = useT();
  const [first, ...others] = teams;
  const more = others.length + moreTeams;
  return (
    <>
      {org ? (
        <Mark org={org} />
      ) : (
        <span
          aria-hidden
          className="flex size-3.5 shrink-0 items-center justify-center rounded-sm bg-foreground/14 text-badge font-semibold"
        >
          {[...t("shell.you")][0]}
        </span>
      )}
      <span className="truncate">
        {doing ??
          (org
            ? [
                org.name,
                first,
                more > 0 && t("chat.moreTeams", { count: String(more) }),
              ]
                .filter(Boolean)
                .join(" ")
            : t("chat.myBot"))}
      </span>
    </>
  );
}
