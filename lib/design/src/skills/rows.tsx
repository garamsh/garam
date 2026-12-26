import {
  BookOpenIcon,
  ChevronRightIcon,
  FileIcon,
  GlobeIcon,
  UsersIcon,
} from "lucide-react";
import { type ReactNode } from "react";

import {
  SettingsList,
  SettingsRow,
  SettingsSwitch,
  SettingsTile,
} from "../settings/frame";
import { useEnv } from "./env";

// A short word beside a skill's name.
export function SkillTag({
  icon,
  children,
}: {
  icon?: "public" | "file" | "org";
  children: ReactNode;
}) {
  return (
    <span className="flex shrink-0 items-center gap-1.5 text-caption font-medium text-muted-foreground [&>svg]:size-3.5">
      {icon === "public" && <GlobeIcon aria-hidden />}
      {icon === "file" && <FileIcon aria-hidden />}
      {icon === "org" && <UsersIcon aria-hidden />}
      {children}
    </span>
  );
}

export function SkillRow({
  name,
  summary,
  tag,
  show,
  toggle,
  children,
}: {
  name: string;
  summary?: string;
  tag?: ReactNode;
  // Opens the skill, where the app can show it.
  show?: () => void;
  // The switch of a skill that is turned off here.
  toggle?: { on: boolean; busy: boolean; run: (on: boolean) => void };
  children?: ReactNode;
}) {
  const { t } = useEnv();
  return (
    <li>
      <SettingsRow
        leading={
          <SettingsTile>
            <BookOpenIcon />
          </SettingsTile>
        }
        title={
          <>
            {show ? (
              // The name's press area is the row's.
              <button
                type="button"
                onClick={show}
                data-name
                className="min-w-0 truncate text-left outline-none after:absolute after:inset-0 focus-visible:after:ring-2 focus-visible:after:ring-ring focus-visible:after:ring-inset"
              >
                {name}
              </button>
            ) : (
              <span data-name className="min-w-0 truncate">
                {name}
              </span>
            )}
            {tag}
          </>
        }
        detail={summary}
      >
        {toggle && (
          <span className="relative flex">
            <SettingsSwitch
              label={t("skills.switch", { name })}
              checked={toggle.on}
              disabled={toggle.busy}
              onChange={toggle.run}
            />
          </span>
        )}
        {children}
        {show && (
          <ChevronRightIcon
            aria-hidden
            className="size-4 shrink-0 text-muted-foreground"
          />
        )}
      </SettingsRow>
    </li>
  );
}

// One group of a bot's or a team's skills, by where they are from.
export function SkillSection({
  title,
  action,
  children,
}: {
  title: string;
  action?: ReactNode;
  // Rows; a group of none is its heading and action alone.
  children: ReactNode[];
}) {
  return (
    <section
      aria-label={title}
      className="mt-8 first-of-type:mt-3 max-md:mt-5 max-md:first-of-type:mt-0"
    >
      <div className="mb-3 flex min-h-8 items-center justify-between gap-3 max-md:mb-2">
        <div className="flex min-w-0 items-baseline gap-2">
          <h2 className="truncate text-name font-semibold">{title}</h2>
          <span className="text-sm text-muted-foreground tabular-nums">
            {children.length}
          </span>
        </div>
        {action}
      </div>
      {children.length > 0 && (
        <SettingsList label={title}>{children}</SettingsList>
      )}
    </section>
  );
}
