import { Button } from "@garam/design/ui/button";
import { useCallback, useState } from "react";

import { useT } from "./i18n";
import { message } from "./message";
import type { Core } from "./place";
import { useRead } from "./useRead";

// The bots members applied to register with the organization (#2838):
// an application waits for an administrator to read the bot's
// instructions and accept or decline it. The organization asks no
// member for a bot (ADR-0335). The organization's own check stands on
// every act.
export function OrgRequests({ core, org }: { core: Core; org: string }) {
  const t = useT();
  const read = useCallback(() => core.orgRegistrations(org), [core, org]);
  const { data, failure, refresh } = useRead(read);
  const [reviewing, setReviewing] = useState<string>();
  const [acting, setActing] = useState(false);
  const [problem, setProblem] = useState<string>();
  const run = (act: () => Promise<unknown>) => {
    setActing(true);
    setProblem(undefined);
    act().then(
      () => {
        setActing(false);
        setReviewing(undefined);
        refresh();
      },
      (error: unknown) => {
        setProblem(t("requests.failed", { reason: message(error, t) }));
        setActing(false);
      },
    );
  };
  const applications = (data ?? []).filter((r) => r.state === "requested");
  return (
    <section
      aria-label={t("admin.requests")}
      className="flex max-w-3xl flex-col gap-4"
    >
      <h1 className="text-2xl font-bold tracking-tight">
        {t("admin.requests")}
      </h1>
      <p className="text-sm text-muted-foreground">{t("requests.desc")}</p>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("requests.readFailed", { reason: failure })}
        </p>
      )}
      {problem && (
        <p role="alert" className="text-xs text-danger">
          {problem}
        </p>
      )}
      {data && !applications.length && (
        <p className="text-sm text-muted-foreground">{t("requests.none")}</p>
      )}
      <Group title={t("requests.applications")} shown={applications.length}>
        {applications.map((r) => (
          <li key={r.slug} className="flex flex-col gap-3 px-4 py-3">
            <Line
              text={t("requests.applied", { owner: r.ownerName, name: r.name })}
            >
              <Button
                variant="outline"
                size="sm"
                disabled={acting}
                onClick={() =>
                  setReviewing(reviewing === r.slug ? undefined : r.slug)
                }
              >
                {t(reviewing === r.slug ? "requests.close" : "requests.review")}
              </Button>
              <Button
                variant="outline"
                size="sm"
                disabled={acting}
                onClick={() => run(() => core.endOrgRegistration(org, r.slug))}
              >
                {t("requests.decline")}
              </Button>
            </Line>
            {reviewing === r.slug && (
              <Review
                core={core}
                org={org}
                slug={r.slug}
                acting={acting}
                accept={(version) =>
                  run(() => core.approveBot(org, r.slug, version))
                }
              />
            )}
          </li>
        ))}
      </Group>
    </section>
  );
}

function Group({
  title,
  shown,
  children,
}: {
  title: string;
  shown: number;
  children: React.ReactNode;
}) {
  if (!shown) return null;
  return (
    <div className="flex flex-col gap-1">
      <h2 className="text-xs font-semibold text-muted-foreground">{title}</h2>
      <ul className="divide-y rounded-xl border bg-card">{children}</ul>
    </div>
  );
}

function Line({ text, children }: { text: string; children: React.ReactNode }) {
  return (
    <div className="flex items-center gap-3">
      <span className="min-w-0 flex-1 text-sm font-semibold">{text}</span>
      {children}
    </div>
  );
}

// What an administrator reads before accepting: the instructions the
// bot would start from, and how its owner's PC isolates it. What is accepted is
// the version read, so the organization refuses another.
function Review({
  core,
  org,
  slug,
  acting,
  accept,
}: {
  core: Core;
  org: string;
  slug: string;
  acting: boolean;
  accept: (version: number) => void;
}) {
  const t = useT();
  const read = useCallback(
    () => core.orgRegistration(org, slug),
    [core, org, slug],
  );
  const { data, failure } = useRead(read);
  return (
    <div className="flex flex-col gap-3">
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("requests.readFailed", { reason: failure })}
        </p>
      )}
      {data && (
        <>
          <dl className="flex flex-col gap-1 text-sm">
            {data.isolation && (
              <div className="flex gap-2">
                <dt className="font-semibold">{t("requests.isolation")}</dt>
                <dd>
                  {data.isolation === "isolated"
                    ? t("requests.isolated")
                    : t("requests.onThisPc")}
                </dd>
              </div>
            )}
          </dl>
          <div className="flex flex-col gap-1">
            <h3 className="text-xs font-semibold text-muted-foreground">
              {t("requests.soul")}
            </h3>
            <p className="whitespace-pre-wrap rounded-md border p-3 text-sm">
              {data.soul}
            </p>
          </div>
          <Button
            size="sm"
            className="self-start"
            disabled={acting}
            onClick={() => accept(data.soulVersion)}
          >
            {t("requests.accept")}
          </Button>
        </>
      )}
    </div>
  );
}
