import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { type FormEvent, useCallback, useState } from "react";

import type { AskedBot } from "./administration";
import { useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import type { Core } from "./place";
import { useRead } from "./useRead";

// Where the organization stands with the bots its members offer, were
// invited to register, or were asked to create (#2838): an application
// waits for an administrator to read the bot's instructions and accept
// or decline it. The organization's own check stands on every act.
export function OrgRequests({
  core,
  org,
  changed,
}: {
  core: Core;
  org: string;
  // Called after an act that moves what the Overview counts.
  changed?: () => void;
}) {
  const t = useT();
  const read = useCallback(async () => {
    const [registrations, asked] = await Promise.all([
      core.orgRegistrations(org),
      core.askedBots(org),
    ]);
    return { registrations, asked };
  }, [core, org]);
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
        changed?.();
      },
      (error: unknown) => {
        setProblem(t("requests.failed", { reason: message(error, t) }));
        setActing(false);
      },
    );
  };
  const applications = (data?.registrations ?? []).filter(
    (r) => r.state === "requested",
  );
  const invited = (data?.registrations ?? []).filter(
    (r) => r.state === "invited",
  );
  const asked = (data?.asked ?? []).filter((q) => q.state === "asked");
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
      {data && !applications.length && !invited.length && !asked.length && (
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
      <Group title={t("requests.invited")} shown={invited.length}>
        {invited.map((r) => (
          <li key={r.slug} className="px-4 py-3">
            <Line
              text={t("requests.invitedLine", {
                owner: r.ownerName,
                name: r.name,
              })}
            >
              <Button
                variant="outline"
                size="sm"
                disabled={acting}
                onClick={() => run(() => core.endOrgRegistration(org, r.slug))}
              >
                {t("requests.cancel")}
              </Button>
            </Line>
          </li>
        ))}
      </Group>
      <Group title={t("requests.asked")} shown={asked.length}>
        {asked.map((q: AskedBot) => (
          <li key={q.id} className="px-4 py-3">
            <Line
              text={t("requests.askedLine", {
                person: q.personName,
                name: q.name,
              })}
            >
              <Button
                variant="outline"
                size="sm"
                disabled={acting}
                onClick={() => run(() => core.withdrawAskedBot(org, q.id))}
              >
                {t("requests.withdraw")}
              </Button>
            </Line>
          </li>
        ))}
      </Group>
      <Reach core={core} org={org} acting={acting} run={run} />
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
// bot would start from, and where it would run. What is accepted is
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
  const runs: Record<string, Word> = {
    member_pc: "requests.runs.member_pc",
    cluster: "requests.runs.cluster",
  };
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
            {data.runsOn && (
              <div className="flex gap-2">
                <dt className="font-semibold">{t("requests.runs")}</dt>
                <dd>
                  {runs[data.runsOn] ? t(runs[data.runsOn]) : data.runsOn}
                </dd>
              </div>
            )}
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

// Asks a member to create a bot for the organization, or invites them
// to register one of their own.
function Reach({
  core,
  org,
  acting,
  run,
}: {
  core: Core;
  org: string;
  acting: boolean;
  run: (act: () => Promise<unknown>) => void;
}) {
  const t = useT();
  const members = useRead(useCallback(() => core.members(org), [core, org]));
  const [user, setUser] = useState("");
  const [name, setName] = useState("");
  const [soul, setSoul] = useState("");
  const person = user || members.data?.find((m) => !m.you)?.id || "";
  const ready = person && name.trim();
  const submit = (event: FormEvent, ask: boolean) => {
    event.preventDefault();
    if (!ready) return;
    run(async () => {
      await (ask
        ? core.askBot(org, person, name.trim(), soul)
        : core.inviteBot(org, person, name.trim()));
      setName("");
      setSoul("");
    });
  };
  return (
    <form
      onSubmit={(event) => submit(event, !!soul.trim())}
      className="flex flex-col gap-3 rounded-xl border p-4"
    >
      <h2 className="text-sm font-semibold">{t("requests.reach")}</h2>
      <label className="flex flex-col gap-1 text-sm">
        {t("requests.member")}
        <select
          value={person}
          onChange={(event) => setUser(event.target.value)}
          className="h-9 rounded-md border bg-background px-2 text-sm"
        >
          {(members.data ?? [])
            .filter((m) => !m.you)
            .map((m) => (
              <option key={m.id} value={m.id}>
                {m.name || m.id}
              </option>
            ))}
        </select>
      </label>
      <label className="flex flex-col gap-1 text-sm">
        {t("requests.name")}
        <Input value={name} onChange={(event) => setName(event.target.value)} />
      </label>
      <label className="flex flex-col gap-1 text-sm">
        {t("requests.askSoul")}
        <Textarea
          value={soul}
          onChange={(event) => setSoul(event.target.value)}
        />
      </label>
      <div className="flex gap-2">
        <Button
          type="submit"
          size="sm"
          disabled={acting || !ready || !!soul.trim()}
        >
          {t("requests.inviteSend")}
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={acting || !ready || !soul.trim()}
          onClick={(event) => submit(event, true)}
        >
          {t("requests.askSend")}
        </Button>
      </div>
    </form>
  );
}
