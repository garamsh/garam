import { useCallback, useState } from "react";

import { Rows } from "../components/rows-loading";
import { SettingsButton } from "../settings/frame";
import { Bare } from "./bare";
import { SkillDialog } from "./dialog";
import { useEnv, useRead } from "./env";
import type { Named, SkillDetail, SkillsPort, SkillTarget } from "./port";
import { chosen, sent, TargetPicker } from "./target";

// Applying a skill: what the bots would be given, whole, against what
// they are given now. The first time, who gets it is chosen here.
export function ApplyDialog({
  port,
  org,
  skill,
  next,
  teams,
  teamsFailed,
  reload,
  close,
}: {
  port: SkillsPort;
  org: string;
  // As last read; it has a draft.
  skill: SkillDetail & { draft: NonNullable<SkillDetail["draft"]> };
  // The number the applied version gets.
  next: number;
  teams: readonly Named[] | undefined;
  teamsFailed: boolean;
  // Reads the skill again.
  reload: () => void;
  close: (done: boolean) => void;
}) {
  const { t, why, stale } = useEnv();
  const { draft, id } = skill;
  const seen = skill.version;
  const [target, setTarget] = useState<SkillTarget>();
  // A version that cannot be read has no name, and none of it is asked.
  const unread = seen !== undefined && !skill.name;
  const load = useCallback(
    async () =>
      seen === undefined || unread ? null : await port.version(org, id, seen),
    [port, org, id, seen, unread],
  );
  const used = useRead(load);
  const first = seen === undefined;
  const version = String(next);
  return (
    <SkillDialog
      title={t("skills.apply.title", { name: draft.name })}
      action={t("skills.apply.action", { version })}
      // Nothing is applied that was not shown against what is in use.
      complete={used.data !== undefined && (!first || chosen(target))}
      run={() =>
        port.apply(org, id, {
          pageVersion: draft.pageVersion,
          seen: seen ?? 0,
          target: first && target ? sent(target) : undefined,
        })
      }
      refused={(error) => {
        if (!stale(error)) return;
        reload();
        return t("skills.apply.moved");
      }}
      close={close}
      late={reload}
    >
      {used.failure !== undefined && (
        <div className="flex flex-wrap items-center gap-2">
          <p role="alert" className="text-xs text-danger">
            {t("skills.failed", { reason: why(used.failure) })}
          </p>
          <SettingsButton onClick={used.reload}>
            {t("skills.retry")}
          </SettingsButton>
        </div>
      )}
      {used.data === undefined && used.failure === undefined && (
        <Rows label={t("skills.apply.reading")} rows={3} avatar={false} />
      )}
      {unread && <p className="text-sm">{t("skills.apply.unread")}</p>}
      {used.data !== undefined && (
        <>
          <Bare
            label={t("skills.apply.name")}
            before={used.data?.name}
            after={draft.name}
          />
          <Bare
            label={t("skills.apply.summary")}
            before={used.data?.summary}
            after={draft.summary}
          />
          <Bare
            label={t("skills.apply.body")}
            before={used.data?.body}
            after={draft.body}
          />
        </>
      )}
      {draft.left > 0 && (
        <p className="text-sm">
          {t("skills.apply.left", { count: String(draft.left) })}
        </p>
      )}
      {first && (
        <TargetPicker
          value={target}
          choose={setTarget}
          teams={teams}
          failed={teamsFailed}
        />
      )}
      <p className="text-sm text-muted-foreground">{t("skills.apply.told")}</p>
    </SkillDialog>
  );
}
