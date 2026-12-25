import { useCallback, useState } from "react";

import { cn } from "../lib/utils";
import { INK } from "../seats/dialog";
import { SETTINGS_BOX, SettingsButton } from "../settings/frame";
import { Button } from "../ui/button";
import { ApplyDialog } from "./apply-dialog";
import { useEnv, useRead } from "./env";
import type { SkillsPort } from "./port";

// What stands above a skill's page: nothing, unless the page differs
// from the version the bots use.
export function SkillPageLine({
  port,
  org,
  id,
  pageVersion,
}: {
  port: SkillsPort;
  org: string;
  id: string;
  // The page's version as it stands: a write reads the skill again.
  pageVersion: number;
}) {
  const { t, why } = useEnv();
  const load = useCallback(() => port.skill(org, id), [port, org, id]);
  const read = useRead(load, pageVersion);
  const { reload } = read;
  const [applying, setApplying] = useState(false);
  const skill = read.data;
  const draft = skill?.draft;
  const versions = skill?.versions;
  const differs = skill?.version !== undefined && !!skill.changed;
  if (!differs && read.failure === undefined) return null;
  return (
    <div className="mb-6">
      {read.failure !== undefined && (
        <div className="flex flex-wrap items-center gap-2">
          <p role="alert" className="text-xs text-danger">
            {t("skills.failed", { reason: why(read.failure) })}
          </p>
          <SettingsButton onClick={reload}>{t("skills.retry")}</SettingsButton>
        </div>
      )}
      {differs && (
        <div className={SETTINGS_BOX}>
          <div className="flex flex-wrap items-center gap-3 px-4.5 py-3">
            <p className="min-w-0 flex-1 basis-40 text-sm">
              {t("skills.inUse", { version: String(skill.version) })}
            </p>
            {versions && draft && (
              <Button
                className={cn("h-9.5", INK)}
                onClick={() => setApplying(true)}
              >
                {t("skills.toBots")}
              </Button>
            )}
          </div>
        </div>
      )}
      {applying && skill && draft && versions && (
        <ApplyDialog
          port={port}
          org={org}
          skill={{ ...skill, draft }}
          next={Math.max(0, ...versions.map((one) => one.version)) + 1}
          // Only a first application chooses teams, and this is none.
          teams={undefined}
          teamsFailed={false}
          reload={reload}
          close={(done) => {
            setApplying(false);
            if (done) reload();
          }}
        />
      )}
    </div>
  );
}
