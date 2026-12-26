import { useCallback, useEffect, useState } from "react";

import { Rows } from "../components/rows-loading";
import { SettingsButton, SettingsFailure } from "../settings/frame";
import { Button } from "../ui/button";
import { useEnv, useRead } from "./env";
import type { LibraryPort, PublicSkill } from "./library-port";
import { type Pick, PickDialog, type PickTab } from "./pick-dialog";
import type { Named, Skill, SkillsPort } from "./port";
import { SkillRow, SkillSection, SkillTag } from "./rows";
import { useSwitch } from "./use-switch";

// How long the public list is good for.
const DAY = 24 * 60 * 60 * 1000;

const ofTeam = (skill: Skill, team: string) =>
  !skill.target?.all && !!skill.target?.teams?.includes(team);

// Whether other teams are given it too, which its switch reaches.
const shared = (skill: Skill) =>
  (skill.target?.teams?.length ?? 0) > 1 || !!skill.target?.others;

// A team's "Skills" tab: what targets the team and what targets the
// whole organization.
export function TeamSkillsTab({
  port,
  org,
  orgName,
  team,
  library,
  show,
  counted,
}: {
  // The same object across draws.
  port: SkillsPort;
  org: string;
  orgName: string;
  team: Named;
  // What the public list is added from, where the app can.
  library?: LibraryPort;
  show?: (skill: string) => void;
  // How many the tab lists, once read.
  counted?: (count: number) => void;
}) {
  const { t, why } = useEnv();
  const read = useRead(useCallback(() => port.skills(org), [port, org]));
  const flip = useSwitch(port, org, read.reload);
  const [adding, setAdding] = useState(false);
  const may = !!read.data?.mayApply;
  // Only an applied skill reaches anyone.
  const applied = (read.data?.items ?? []).filter(
    (skill) => skill.version !== undefined,
  );
  const theirs = applied.filter(
    (skill) => ofTeam(skill, team.id) && (may || skill.on),
  );
  const everyone = applied.filter((skill) => skill.target?.all && skill.on);
  const count = read.data ? theirs.length + everyone.length : undefined;
  useEffect(() => {
    if (count !== undefined) counted?.(count);
  }, [count, counted]);

  const row = (skill: Skill, switched?: boolean) => (
    <SkillRow
      key={skill.id}
      name={skill.name || t("skills.unreadable")}
      summary={skill.summary}
      tag={
        switched &&
        shared(skill) && <SkillTag>{t("skills.tag.shared")}</SkillTag>
      }
      show={show && (() => show(skill.id))}
      toggle={
        switched && may
          ? {
              on: skill.on,
              busy: flip.busy,
              run: (on) => flip.run(skill, on),
            }
          : undefined
      }
    />
  );

  return (
    <div>
      {flip.failure && (
        <div className="mb-3">
          <SettingsFailure>{flip.failure}</SettingsFailure>
        </div>
      )}
      {read.failure !== undefined && (
        <div className="mb-3 flex flex-wrap items-center gap-2">
          <SettingsFailure>
            {t("skills.failed", { reason: why(read.failure) })}
          </SettingsFailure>
          <SettingsButton onClick={read.reload}>
            {t("skills.retry")}
          </SettingsButton>
        </div>
      )}
      {!read.data && read.failure === undefined && (
        <Rows label={t("skills.reading")} avatar={false} />
      )}
      {read.data && (
        <>
          {(theirs.length > 0 || may) && (
            <SkillSection
              title={team.name}
              action={
                may && (
                  <Button
                    className="h-8.5 rounded-row px-3.25 font-[550]"
                    onClick={() => setAdding(true)}
                  >
                    {t("skills.add")}
                  </Button>
                )
              }
            >
              {theirs.map((skill) => row(skill, true))}
            </SkillSection>
          )}
          {everyone.length > 0 && (
            <SkillSection title={t("skills.from.org", { name: orgName })}>
              {everyone.map((skill) => row(skill))}
            </SkillSection>
          )}
          {!may && !theirs.length && !everyone.length && (
            <p className="text-sm text-muted-foreground">{t("skills.none")}</p>
          )}
        </>
      )}
      {adding && may && (
        <TeamPick
          port={port}
          org={org}
          orgName={orgName}
          team={team}
          skills={applied}
          library={library}
          added={read.reload}
          close={() => setAdding(false)}
        />
      )}
    </div>
  );
}

// The window a team's skill is picked from: the organization's applied
// ones and the public list.
function TeamPick({
  port,
  org,
  orgName,
  team,
  skills,
  library,
  added,
  close,
}: {
  port: SkillsPort;
  org: string;
  orgName: string;
  team: Named;
  skills: Skill[];
  library?: LibraryPort;
  added: () => void;
  close: () => void;
}) {
  const { t, why, when } = useEnv();
  const list = useRead(
    useCallback(async () => {
      const read = await library?.browse();
      const old =
        !!read?.publicAsOf && Date.now() - Date.parse(read.publicAsOf) > DAY;
      return { public: read?.public ?? [], asOf: read?.publicAsOf, old };
    }, [library]),
  );

  const orgPick = (skill: Skill): Pick => ({
    key: skill.id,
    name: skill.name || t("skills.unreadable"),
    summary: skill.summary,
    added: !!skill.target?.all || ofTeam(skill, team.id),
    show: async () => {
      // The version in use, which is what the team would be given.
      const text = await port.version(org, skill.id, skill.version!);
      return {
        ...text,
        origin: { kind: "org", org: orgName },
        add: () =>
          port.change(org, skill.id, {
            on: true,
            seen: skill.version,
            target: {
              teams: [...(skill.target?.teams ?? []), team.id],
              others: skill.target?.others,
            },
          }),
      };
    },
  });
  const publicPick = (skill: PublicSkill): Pick => ({
    key: skill.id,
    name: skill.name,
    summary: skill.summary,
    public: true,
    show: async () => ({
      name: skill.name,
      summary: skill.summary,
      body: skill.body,
      origin: { kind: "public", ...skill },
      left: skill.left,
      unchecked: true,
      blocked: list.data?.old
        ? [t("library.old"), list.data.asOf && when(list.data.asOf)]
            .filter(Boolean)
            .join(" ")
        : undefined,
      add: () =>
        library!.add({
          source: { kind: "public", id: skill.id, version: skill.version },
          sha256: skill.sha256,
          to: { org, target: { teams: [team.id] } },
        }),
    }),
  });

  const tabs: PickTab[] = [
    { id: "org", label: orgName, picks: skills.map(orgPick) },
  ];
  if (library && list.data)
    tabs.push({
      id: "public",
      label: t("skills.pick.public"),
      picks: list.data.public.map(publicPick),
    });
  return (
    <PickDialog
      title={t("skills.add.toTeam", { name: team.name })}
      tabs={tabs}
      failure={
        list.failure === undefined
          ? undefined
          : t("skills.failed", { reason: why(list.failure) })
      }
      added={added}
      close={close}
    />
  );
}
