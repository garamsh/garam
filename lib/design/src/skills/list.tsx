import { BookOpenIcon, ChevronRightIcon } from "lucide-react";
import { useCallback, useState } from "react";

import { Rows } from "../components/rows-loading";
import {
  SettingsButton,
  SettingsEmpty,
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
}: {
  port: SkillsPort;
  org: string;
  show: (skill: string) => void;
  openPage: (skill: string) => void;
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
    <SettingsPage
      title={t("skills.title")}
      action={
        may && (
          <SettingsButton onClick={() => setMaking(true)}>
            {t("skills.new")}
          </SettingsButton>
        )
      }
    >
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
        ) : skills.length === 0 ? (
          <SettingsEmpty>{t("skills.none")}</SettingsEmpty>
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
