import {
  BookOpenIcon,
  ChevronRightIcon,
  FileTextIcon,
  GitBranchIcon,
  GlobeIcon,
  PencilIcon,
  UsersIcon,
} from "lucide-react";

import { BotAvatar } from "../components/bot-avatar";
import {
  SettingsEmpty,
  SettingsList,
  SettingsRow,
  SettingsTile,
} from "../settings/frame";
import { useEnv } from "./env";
import type { Bots, LibraryBot, OwnSkill } from "./library-port";

const SOURCES = {
  public: GlobeIcon,
  github: GitBranchIcon,
  file: FileTextIcon,
  own: PencilIcon,
  org: UsersIcon,
};

// The faces a row draws before it counts.
const FACES = 4;

// Where a skill is used, in words.
export function useUsedWords(bots: LibraryBot[] | undefined) {
  const { t } = useEnv();
  return (used: Bots) => {
    if (used === "all") return t("library.used.all");
    if (!used.length) return t("library.used.none");
    const names = used.map((id) => bots?.find((bot) => bot.id === id)?.name);
    // A bot that was not read is counted and not named.
    return names.every(Boolean)
      ? names.join(", ")
      : used.length === 1
        ? t("library.used.one")
        : t("library.used.count", { count: String(used.length) });
  };
}

// The person's own skills, each with where it is from and used.
// What is said of a skill whose words were not read.
export const STATES = {
  gone: "library.gone",
  unread: "library.unreadNow",
  denied: "library.denied",
} as const;

export function InUse({
  skills,
  bots,
  show,
}: {
  skills: OwnSkill[];
  bots: LibraryBot[] | undefined;
  show: (id: string) => void;
}) {
  const { t } = useEnv();
  const words = useUsedWords(bots);
  if (!skills.length)
    return <SettingsEmpty>{t("library.mine.none")}</SettingsEmpty>;
  return (
    <SettingsList label={t("library.mine")}>
      {skills.map((skill) => {
        const { kind } = skill.origin;
        const faces =
          skill.bots === "all"
            ? []
            : skill.bots.flatMap(
                (id) => bots?.filter((b) => b.id === id) ?? [],
              );
        const drawn =
          skill.bots !== "all" &&
          faces.length === skill.bots.length &&
          faces.length > 0 &&
          faces.length <= FACES;
        const Icon = SOURCES[kind];
        return (
          <li key={skill.id}>
            <SettingsRow
              leading={
                <span className="max-md:hidden">
                  <SettingsTile>
                    <BookOpenIcon />
                  </SettingsTile>
                </span>
              }
              title={
                <span className="flex min-w-0 flex-wrap items-center gap-x-2">
                  <button
                    type="button"
                    onClick={() => show(skill.id)}
                    className="min-w-0 text-left wrap-anywhere outline-none after:absolute after:inset-0 focus-visible:after:ring-2 focus-visible:after:ring-ring focus-visible:after:ring-inset"
                  >
                    {skill.state ? t("library.org.skill") : skill.name}
                  </button>
                  <span className="flex items-center gap-1 text-caption font-medium text-muted-foreground">
                    <Icon aria-hidden className="size-3" />
                    {kind === "org"
                      ? skill.origin.org
                      : t(`library.from.${kind}`)}
                  </span>
                  {skill.newer && (
                    <span className="flex items-center gap-1.5 text-caption font-medium text-muted-foreground">
                      <span
                        aria-hidden
                        className="size-1.5 rounded-full bg-warn"
                      />
                      {t("library.newer")}
                    </span>
                  )}
                </span>
              }
              detail={skill.state ? t(STATES[skill.state]) : skill.summary}
            >
              {drawn ? (
                <span
                  role="img"
                  aria-label={words(skill.bots)}
                  className="flex -space-x-2"
                >
                  {faces.map((bot) => (
                    <BotAvatar
                      key={bot.id}
                      botId={bot.id}
                      look={bot.look}
                      size={26}
                      className="rounded-full bg-muted ring-2 ring-card"
                    />
                  ))}
                </span>
              ) : (
                <span className="max-w-60 truncate text-sm text-muted-foreground">
                  {words(skill.bots)}
                </span>
              )}
              <ChevronRightIcon
                aria-hidden
                className="size-4 shrink-0 text-muted-foreground"
              />
            </SettingsRow>
          </li>
        );
      })}
    </SettingsList>
  );
}
