import { UsersIcon, XIcon } from "lucide-react";
import { type ReactNode, useCallback, useState } from "react";

import { Rows } from "../components/rows-loading";
import {
  SETTINGS_BOX,
  SettingsButton,
  SettingsFailure,
  SettingsList,
  SettingsPage,
  SettingsRow,
  SettingsSection,
  SettingsSwitch,
  SettingsTile,
} from "../settings/frame";
import { cn } from "../lib/utils";
import { INK } from "../seats/dialog";
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "../ui/breadcrumb";
import { Button } from "../ui/button";
import { ApplyDialog } from "./apply-dialog";
import { SkillDialog } from "./dialog";
import { useEnv, useRead } from "./env";
import type { SkillsPort, SkillTarget } from "./port";
import { chosen, sent, TargetPicker, useTargetWords } from "./target";
import { useSwitch } from "./use-switch";

// One skill: what waits to be applied, who gets it and its versions.
export function SkillPage({
  port,
  org,
  id,
  back,
  openPage,
}: {
  port: SkillsPort;
  org: string;
  id: string;
  back: () => void;
  openPage: (skill: string) => void;
}) {
  const { t, why, when } = useEnv();
  const load = useCallback(() => port.skill(org, id), [port, org, id]);
  const read = useRead(load);
  const loadTeams = useCallback(() => port.teams(org), [port, org]);
  const teams = useRead(loadTeams);
  // A name that cannot be read is left out, so no failure is said.
  const loadMembers = useCallback(() => port.members(org), [port, org]);
  const members = useRead(loadMembers);
  const { words, name } = useTargetWords(teams.data);
  const [open, setOpen] = useState<"apply" | "delete" | "who">();
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<string>();
  const flip = useSwitch(port, org, read.reload);
  const skill = read.data;
  const failure = read.failure ?? teams.failure;
  const unread = failure !== undefined && (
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
  );
  const crumbs = (
    <Breadcrumb className="mb-3">
      <BreadcrumbList>
        <BreadcrumbItem>
          <button
            type="button"
            onClick={back}
            className="hover:text-foreground"
          >
            {t("skills.title")}
          </button>
        </BreadcrumbItem>
        {skill && (
          <>
            <BreadcrumbSeparator />
            <BreadcrumbItem>
              <BreadcrumbPage className="wrap-anywhere">
                {skill.name}
              </BreadcrumbPage>
            </BreadcrumbItem>
          </>
        )}
      </BreadcrumbList>
    </Breadcrumb>
  );
  if (!skill) {
    return (
      <div className="mx-auto w-full max-w-220">
        {crumbs}
        {unread || <Rows label={t("skills.reading")} rows={3} />}
      </div>
    );
  }
  const { version, draft, target } = skill;
  const applied = version !== undefined;
  const next =
    Math.max(0, ...(skill.versions ?? []).map((one) => one.version)) + 1;
  // Only who may apply is told the versions.
  const may = skill.versions !== undefined;
  const who = (grn: string | undefined) =>
    members.data?.find((one) => one.id === grn)?.name;
  const change = (of: { target?: SkillTarget; version?: number }) => {
    setBusy(true);
    setRefused(undefined);
    port
      .change(org, id, { seen: version, ...of })
      .then(
        () => undefined,
        (error: unknown) =>
          setRefused(t("skills.failed", { reason: why(error) })),
      )
      .then(() => {
        setBusy(false);
        read.reload();
      });
  };
  const waiting =
    may && skill.page === "here" && draft && (!applied || skill.changed);
  const teamIds = target?.teams ?? [];
  // The last team goes only where others stay.
  const removable = teamIds.length > 1 || !!target?.others;
  const changer = who(skill.changedBy);
  return (
    <div className="mx-auto w-full max-w-220">
      {crumbs}
      <SettingsPage
        title={skill.name}
        action={
          <div className="flex items-center gap-3">
            {skill.page === "here" && draft && (
              <SettingsButton onClick={() => openPage(id)}>
                {t("skills.open")}
              </SettingsButton>
            )}
            {may && applied && (
              <SettingsSwitch
                label={t("skills.switch", { name: skill.name })}
                checked={skill.on}
                disabled={flip.busy}
                onChange={(on) => flip.run(skill, on)}
              />
            )}
          </div>
        }
      >
        {(unread || flip.failure || refused) && (
          <div className="flex flex-col gap-2">
            {unread}
            {flip.failure && <SettingsFailure>{flip.failure}</SettingsFailure>}
            {refused && <SettingsFailure>{refused}</SettingsFailure>}
          </div>
        )}
        {skill.page !== "here" && (
          <Box>
            <p className="min-w-0 flex-1 text-sm">
              {t(`skills.page.${skill.page}`)}
            </p>
            {may && skill.page === "gone" && (
              <SettingsButton onClick={() => setOpen("delete")}>
                {t("skills.delete")}
              </SettingsButton>
            )}
          </Box>
        )}
        {waiting && (
          <Box>
            <div className="min-w-0 flex-1 basis-48">
              <p className="text-sm font-semibold">
                {t(applied ? "skills.changedTitle" : "skills.notApplied")}
              </p>
              {applied && (
                <p className="mt-0.5 text-xs text-muted-foreground">
                  {skill.changedAt &&
                    t(changer ? "skills.changedBy" : "skills.changedAt", {
                      name: changer ?? "",
                      when: when(skill.changedAt),
                    }) + " "}
                  {t("skills.inUse", { version: String(version) })}
                </p>
              )}
            </div>
            <Button
              className={cn("h-9.5", INK)}
              onClick={() => setOpen("apply")}
            >
              {t("skills.review")}
            </Button>
          </Box>
        )}
        {target && (
          <SettingsSection
            title={t("skills.who")}
            action={
              may &&
              teams.data && (
                <SettingsButton disabled={busy} onClick={() => setOpen("who")}>
                  {t("skills.who.change")}
                </SettingsButton>
              )
            }
          >
            {target.all || (!teamIds.length && !target.others) ? (
              <SettingsList label={t("skills.who")}>
                <li>
                  <SettingsRow title={words(target)} />
                </li>
              </SettingsList>
            ) : (
              <SettingsList label={t("skills.who")}>
                {teamIds.map((team) => (
                  <li key={team}>
                    <SettingsRow
                      leading={
                        <SettingsTile>
                          <UsersIcon />
                        </SettingsTile>
                      }
                      title={
                        <span className="min-w-0 wrap-anywhere">
                          {name(team)}
                        </span>
                      }
                    >
                      {may && removable && (
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          aria-label={t("skills.who.remove", {
                            name: name(team),
                          })}
                          disabled={busy}
                          onClick={() =>
                            change({
                              target: {
                                teams: teamIds.filter((one) => one !== team),
                              },
                            })
                          }
                        >
                          <XIcon aria-hidden />
                        </Button>
                      )}
                    </SettingsRow>
                  </li>
                ))}
                {target.others && (
                  <li>
                    <SettingsRow
                      leading={
                        <SettingsTile>
                          <UsersIcon />
                        </SettingsTile>
                      }
                      title={t("skills.otherTeams")}
                    />
                  </li>
                )}
              </SettingsList>
            )}
          </SettingsSection>
        )}
        {!!skill.versions?.length && (
          <SettingsSection title={t("skills.versions")}>
            <SettingsList label={t("skills.versions")}>
              {[...skill.versions]
                .sort((a, b) => b.version - a.version)
                .map((one) => {
                  const number = String(one.version);
                  const by = who(one.appliedBy);
                  return (
                    <li key={one.version}>
                      <SettingsRow
                        title={t("skills.version", { version: number })}
                        detail={t(by ? "skills.appliedBy" : "skills.applied", {
                          name: by ?? "",
                          when: when(one.appliedAt),
                        })}
                        wrap
                      >
                        {one.version === version ? (
                          <span className="text-xs text-muted-foreground">
                            {t("skills.current")}
                          </span>
                        ) : (
                          <SettingsButton
                            disabled={busy}
                            aria-label={`${t("skills.use")} v${number}`}
                            onClick={() => change({ version: one.version })}
                          >
                            {t("skills.use")}
                          </SettingsButton>
                        )}
                      </SettingsRow>
                    </li>
                  );
                })}
            </SettingsList>
          </SettingsSection>
        )}
      </SettingsPage>
      {open === "apply" && draft && (
        <ApplyDialog
          port={port}
          org={org}
          skill={{ ...skill, draft }}
          next={next}
          teams={teams.data}
          reload={read.reload}
          close={(done) => {
            setOpen(undefined);
            if (done) read.reload();
          }}
        />
      )}
      {open === "who" && target && teams.data && (
        <WhoDialog
          target={target}
          teams={teams.data}
          run={(next) =>
            port.change(org, id, { seen: version, target: sent(next) })
          }
          close={() => {
            setOpen(undefined);
            read.reload();
          }}
        />
      )}
      {open === "delete" && (
        <SkillDialog
          title={t("skills.delete.title", { name: skill.name })}
          action={t("skills.delete")}
          destroys
          complete
          run={() => port.remove(org, id)}
          close={(done) => {
            setOpen(undefined);
            if (done) back();
          }}
        >
          <p className="text-sm">{t("skills.delete.about")}</p>
        </SkillDialog>
      )}
    </div>
  );
}

// One child, so the box draws no line between what is in it.
function Box({ children }: { children: ReactNode }) {
  return (
    <div className={SETTINGS_BOX}>
      <div className="flex flex-wrap items-center gap-3 px-4.5 py-4">
        {children}
      </div>
    </div>
  );
}

function WhoDialog({
  target,
  teams,
  run,
  close,
}: {
  target: SkillTarget;
  teams: Parameters<typeof TargetPicker>[0]["teams"];
  run: (target: SkillTarget) => Promise<unknown>;
  close: () => void;
}) {
  const { t } = useEnv();
  const [value, setValue] = useState(target);
  return (
    <SkillDialog
      title={t("skills.who")}
      action={t("skills.save")}
      complete={chosen(value)}
      run={() => run(value)}
      close={close}
    >
      <TargetPicker
        value={value}
        // Teams the caller may not read stay whatever they pick.
        choose={(next) =>
          setValue(next.all ? next : { ...next, others: target.others })
        }
        teams={teams}
      />
    </SkillDialog>
  );
}
