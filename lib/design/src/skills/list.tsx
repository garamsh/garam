import { BookOpenIcon, ChevronRightIcon } from "lucide-react";
import { useCallback, useState } from "react";

import { Rows } from "../components/rows-loading";
import { cn } from "../lib/class-names";
import {
  SETTINGS_BOX,
  SettingsButton,
  SettingsFailure,
  SettingsList,
  SettingsPage,
  SettingsRow,
  SettingsSwitch,
  SettingsTile,
} from "../settings/frame";
import { useEnv, useRead } from "./env";
import { NewSkill } from "./new-skill";
import type { Skill, SkillsPort } from "./port";
import { useSwitch } from "./use-switch";
import { useTargetWords } from "./target";

// The page changed since the version in use.
function Changed() {
  const { t } = useEnv();
  return (
    <span className="flex shrink-0 items-center gap-1.5 text-xs font-normal text-muted-foreground">
      <span aria-hidden className="size-1.5 rounded-full bg-warn" />
      {t("skills.changed")}
    </span>
  );
}

// The organization's skills.
export function SkillList({
  port,
  org,
  show,
  openPage,
  browse,
}: {
  port: SkillsPort;
  org: string;
  show: (skill: string) => void;
  openPage: (skill: string) => void;
  browse?: () => void;
}) {
  const { t, why } = useEnv();
  const load = useCallback(() => port.skills(org), [port, org]);
  const read = useRead(load, undefined, {
    org,
    screen: "skills",
    id: "list",
  });
  const loadTeams = useCallback(() => port.teams(org), [port, org]);
  const teams = useRead(loadTeams, undefined, {
    org,
    screen: "skills",
    id: "teams",
  });
  const { words } = useTargetWords(teams.data, teams.failure !== undefined);
  const [making, setMaking] = useState(false);
  const flip = useSwitch(port, org, read.reload);
  const skills = read.data?.items;
  const may = !!read.data?.mayApply;
  const failure = read.failure ?? teams.failure;
  // With no skill yet the box holds what there is to do, so the head
  // does not say it a second time.
  const none = skills?.length === 0;
  const make = may && (
    <SettingsButton onClick={() => setMaking(true)}>
      {t("skills.new")}
    </SettingsButton>
  );
  const row = (skill: Skill) => {
    const target = words(skill.target);
    // No name: the version in use could not be read.
    const name = skill.name || t("skills.unreadable");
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
            <>
              {/* The name's press area is the row's. */}
              <button
                type="button"
                onClick={() => show(skill.id)}
                className="min-w-0 text-left wrap-anywhere outline-none after:absolute after:inset-0 focus-visible:after:ring-2 focus-visible:after:ring-ring focus-visible:after:ring-inset"
              >
                {name}
              </button>
              {skill.changed && <Changed />}
            </>
          }
          detail={
            <>
              <span className="max-md:hidden">{skill.summary}</span>
              <span className="md:hidden">{target}</span>
            </>
          }
        >
          <span
            title={target}
            className="max-w-60 truncate text-xs text-muted-foreground max-md:hidden"
          >
            {target}
          </span>
          {/* Only an applied skill has a switch. */}
          {may && skill.version !== undefined && (
            <span className="relative flex">
              <SettingsSwitch
                label={t("skills.switch", { name })}
                checked={skill.on}
                disabled={flip.busy}
                onChange={(on) => flip.run(skill, on)}
              />
            </span>
          )}
          <ChevronRightIcon
            aria-hidden
            className="size-4 shrink-0 text-muted-foreground max-md:hidden"
          />
        </SettingsRow>
      </li>
    );
  };
  return (
    <SettingsPage title={t("skills.title")} action={!none && make}>
      <div className="flex flex-col gap-3">
        {flip.failure && <SettingsFailure>{flip.failure}</SettingsFailure>}
        {failure !== undefined && (
          <div className="flex items-center gap-2">
            <SettingsFailure>
              {t("skills.failed", { reason: why(failure) })}
            </SettingsFailure>
            <SettingsButton
              onClick={() => {
                read.reload();
                teams.reload();
              }}
            >
              {t("skills.retry")}
            </SettingsButton>
          </div>
        )}
        {!skills ? (
          read.failure === undefined && (
            <Rows label={t("skills.reading")} rows={3} />
          )
        ) : none ? (
          <div
            className={cn(
              SETTINGS_BOX,
              "flex flex-wrap items-center gap-x-4 gap-y-3 px-4 py-4",
            )}
          >
            <div className="min-w-0 flex-1 basis-64 text-sm">
              <p className="font-semibold">{t("skills.none.title")}</p>
              {browse && may && (
                <p className="text-muted-foreground">{t("skills.none.how")}</p>
              )}
            </div>
            {(browse || may) && (
              <div className="flex flex-wrap gap-2">
                {browse && (
                  <SettingsButton onClick={browse}>
                    {t("library.browse")}
                  </SettingsButton>
                )}
                {make}
              </div>
            )}
          </div>
        ) : (
          <SettingsList label={t("skills.title")}>
            {skills.map(row)}
          </SettingsList>
        )}
      </div>
      {making && (
        <NewSkill
          create={(title) => port.create(org, title)}
          made={openPage}
          close={() => setMaking(false)}
          late={read.reload}
        />
      )}
    </SettingsPage>
  );
}
