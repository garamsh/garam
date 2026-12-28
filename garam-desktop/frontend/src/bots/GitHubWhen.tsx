import { useCallback } from "react";

import type { HubCore } from "../core/hub";
import { useT } from "../i18n";
import { usePolled } from "../lib/usePolled";
import { Pick } from "./AutomationPage";

// How long after one answer GitHub is asked again.
const AGAIN_MS = 60_000;

export interface GitHubFields {
  repository: string;
  // 0 where none is picked, or a ref is waited on.
  pullRequest: number;
  ref: string;
  checks: boolean;
  days: number;
}

const DAYS = [1, 2, 3, 7, 14, 30];

// Which pull request starts it, when and until when, picked from what the
// bot's GitHub connector reaches.
export function GitHubWhen({
  core,
  bot,
  value,
  onChange,
}: {
  core: Pick<HubCore, "gitHubRepositories" | "gitHubPullRequests">;
  bot: string;
  value: GitHubFields;
  onChange: (value: GitHubFields) => void;
}) {
  const t = useT();
  const { repository, pullRequest, ref, checks, days } = value;
  const readRepositories = useCallback(
    async () => ({ bot, names: await core.gitHubRepositories(bot) }),
    [core, bot],
  );
  const repositories = usePolled(readRepositories, AGAIN_MS);
  const readPulls = useCallback(
    async () => ({
      repository,
      pulls: repository ? await core.gitHubPullRequests(bot, repository) : [],
    }),
    [core, bot, repository],
  );
  const pulls = usePolled(readPulls, AGAIN_MS);
  // What was read of another bot or repository offers nothing here.
  const names =
    repositories.data?.bot === bot ? repositories.data.names : undefined;
  const listed =
    pulls.data?.repository === repository ? pulls.data.pulls : undefined;
  const offered = (listed ?? []).map((one) => ({
    value: String(one.number),
    label: `#${one.number} ${one.title}`,
  }));
  // The one saved is kept, though GitHub lists it no more.
  if (pullRequest && !offered.some((one) => one.value === String(pullRequest)))
    offered.unshift({
      value: String(pullRequest),
      label: `#${pullRequest}`,
    });
  if (ref) offered.unshift({ value: "ref", label: ref });
  const failure = repositories.failure ?? pulls.failure;

  return (
    <>
      <div className="flex flex-wrap items-center gap-2">
        <Pick
          label={t("automations.repository")}
          value={repository}
          placeholder={t(
            names ? "automations.pickRepository" : "automations.reading",
          )}
          options={[
            ...new Set([...(repository ? [repository] : []), ...(names ?? [])]),
          ].map((name) => ({ value: name, label: name }))}
          onChange={(next) =>
            next !== repository &&
            onChange({ ...value, repository: next, pullRequest: 0, ref: "" })
          }
        />
        <Pick
          label={t("automations.pullRequest")}
          value={ref ? "ref" : pullRequest ? String(pullRequest) : ""}
          placeholder={t("automations.pickPullRequest")}
          disabled={!repository}
          className="w-80"
          options={offered}
          onChange={(next) =>
            next !== "ref" &&
            onChange({ ...value, pullRequest: Number(next), ref: "" })
          }
        />
        <Pick
          label={t("automations.condition")}
          value={checks || ref ? "checks" : "merged"}
          disabled={!!ref}
          className="w-80"
          options={[
            { value: "merged", label: t("automations.onMerged") },
            { value: "checks", label: t("automations.onChecks") },
          ]}
          onChange={(next) => onChange({ ...value, checks: next === "checks" })}
        />
        <span className="ml-3 text-muted-foreground">
          {t("automations.deadline")}
        </span>
        <Pick
          label={t("automations.deadline")}
          value={String(days)}
          className="w-32"
          options={[...new Set([...DAYS, days])]
            .sort((a, b) => a - b)
            .map((count) => ({
              value: String(count),
              label: t("automations.dayCount", { count }),
            }))}
          onChange={(next) => onChange({ ...value, days: Number(next) })}
        />
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("automations.readFailed", { reason: failure })}
        </p>
      )}
      <p className="text-muted-foreground">{t("automations.onceRuns")}</p>
    </>
  );
}
