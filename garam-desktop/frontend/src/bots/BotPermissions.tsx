import { useHanded } from "@garam/design/hooks/use-handed";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { useCallback, useEffect, useState } from "react";

import { useDaemonRead } from "../lib/useDaemonRead";
import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import type { HubCore, OrganizationDecisions } from "../core/hub";
import { useFormat, useT } from "../i18n";
import { message } from "../lib/message";
import type { Bot, BotSettings, Core } from "../core/place";
import { usePolled } from "../lib/usePolled";

// The owner of the place's own Bot, the one the app may write.
const OWN = "cluster";

// A DNS name whose last label begins with a letter, as the Bot's
// declaration asks of an egress host.
const HOST = /^([a-z0-9]([-a-z0-9]*[a-z0-9])?\.)*[a-z]([-a-z0-9]*[a-z0-9])?$/;

// The words for what an organization decides.
const ACTIONS = {
  "tool-call": "botPermissions.action.tool-call",
  "site-reach": "botPermissions.action.site-reach",
  "secret-use": "botPermissions.action.secret-use",
} as const;

// What one bot may do: who holds a standing allow to chat with, mail
// and wake it, with the PC-wide limits that stand over those allows,
// and the sites it may reach, which its declaration holds.
export function BotPermissions({
  core,
  bot,
  called = bot.name,
  changed,
}: {
  core: HubCore & Pick<Core, "readBot" | "updateBot">;
  bot: Bot;
  // The bot's name to people, absent where it was not read.
  called?: string;
  changed: () => void;
}) {
  const { name } = bot;
  const t = useT();
  const format = useFormat();
  const read = useCallback(() => core.botPermissions(name), [core, name]);
  const { data, failure, refresh } = usePolled(read);
  const [who, setWho] = useHanded(`botAccess.who ${name}`, "");
  const [problem, setProblem] = useState<string>();
  const [busy, setBusy] = useState(false);

  const [declared, setDeclared] = useState<BotSettings>();
  const [decisions, setDecisions] = useState<OrganizationDecisions>();
  const [host, setHost] = useHanded(`botAccess.site ${name}`, "");

  const readDeclared = useCallback(
    (current: () => boolean) =>
      core.readBot(name).then(
        (bot) => {
          if (!current()) return;
          setDeclared(bot);
          setProblem(undefined);
        },
        (error: unknown) => {
          if (current())
            setProblem(
              t("botPermissions.readFailed", { reason: message(error, t) }),
            );
          return false;
        },
      ),
    [core, name, t],
  );
  useDaemonRead(readDeclared);

  const declaredHosts = (declared?.settings.environment.internet ?? []).join(
    ",",
  );
  useEffect(() => {
    if (!declared) return;
    core
      .organizationDecisions(
        name,
        declaredHosts ? declaredHosts.split(",") : [],
      )
      .then(setDecisions, (error: unknown) =>
        setProblem(
          t("botPermissions.readFailed", { reason: message(error, t) }),
        ),
      );
  }, [core, name, declared, declaredHosts, t]);

  const run = (step: Promise<unknown>) => {
    setBusy(true);
    setProblem(undefined);
    return step
      .catch((error: unknown) =>
        setProblem(
          t("botPermissions.changeFailed", { reason: message(error, t) }),
        ),
      )
      .finally(() => {
        setBusy(false);
        refresh();
      });
  };

  const hosts = declared?.settings.environment.internet ?? [];
  const writable =
    declared?.owner === OWN && declared.origin !== Origin.OriginFile;
  // The declaration is read again for each write, so a change made on
  // another tab since this one opened is kept, and only the sites change.
  const writeHosts = (change: (current: string[]) => string[]) => {
    void run(
      core.readBot(name).then(async (fresh) => {
        const current = fresh.settings.environment.internet ?? [];
        const next = change(current);
        if (
          next.length === current.length &&
          next.every((h, i) => h === current[i])
        ) {
          setDeclared(fresh);
          return;
        }
        const form = {
          ...fresh.settings,
          environment: { ...fresh.settings.environment, internet: next },
        };
        await core.updateBot(name, form);
        setDeclared({ ...fresh, settings: form });
        changed();
      }),
    );
  };
  const addHost = () => {
    const one = host.trim().toLowerCase();
    if (!HOST.test(one)) {
      setProblem(t("botPermissions.badHost"));
      return;
    }
    setHost("");
    writeHosts((current) =>
      current.includes(one) ? current : [...current, one],
    );
  };

  const formatDateTime = (at: string) =>
    format.dateTime(at, {
      dateStyle: "medium",
      timeStyle: "short",
    });
  const limits = data?.limits;
  return (
    <div className="flex flex-col gap-5">
      {problem && (
        <p role="alert" className="text-xs text-danger">
          {problem}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("botPermissions.readFailed", { reason: failure })}
        </p>
      )}
      <section className="flex flex-col gap-2">
        <h2 className="text-sm font-semibold">
          {t("botPermissions.senders", { name: called })}
        </h2>
        {data?.senders.length === 0 && (
          <p className="text-sm text-muted-foreground">
            {t("botPermissions.noSenders")}
          </p>
        )}
        {data && data.senders.length > 0 && (
          <ul className="divide-y rounded-xl border bg-card">
            {data.senders.map((one) => (
              <li
                key={one.id}
                className="flex items-center gap-3 px-4 py-3 text-sm"
              >
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-semibold">
                    {one.name}
                  </span>
                  <span className="block text-xs text-muted-foreground">
                    {one.mailOnly
                      ? t("botPermissions.mailOnly")
                      : t("botPermissions.covers")}
                  </span>
                </span>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={busy}
                  aria-label={t("botPermissions.takeBackNamed", {
                    name: one.name,
                  })}
                  onClick={() => run(core.takeBackSender(name, one.id))}
                >
                  {t("botConnectors.takeBack")}
                </Button>
              </li>
            ))}
          </ul>
        )}
        {data && data.others.length > 0 && (
          <div className="flex items-center gap-2">
            <select
              aria-label={t("botPermissions.pick")}
              value={who}
              onChange={(event) => setWho(event.target.value)}
              className="h-9 rounded-md border bg-background px-2 text-sm"
            >
              <option value="" />
              {data.others.map((one) => (
                <option key={one.id} value={one.id}>
                  {one.name}
                </option>
              ))}
            </select>
            <Button
              size="sm"
              disabled={busy || !who}
              onClick={() => {
                const sender = who;
                setWho("");
                void run(core.allowSender(name, sender));
              }}
            >
              {t("botPermissions.allow")}
            </Button>
          </div>
        )}
        {limits && (
          <p className="text-xs text-muted-foreground">
            {t("botPermissions.limits", {
              mails: String(limits.mailsPerHour),
              depth: String(limits.wakeDepth),
              wakes: String(limits.wakes),
            })}
          </p>
        )}
      </section>
      <section className="flex flex-col gap-2">
        <h2 className="text-sm font-semibold">{t("botPermissions.hosts")}</h2>
        {declared && hosts.length === 0 && (
          <p className="text-sm text-muted-foreground">
            {t("botPermissions.noHosts")}
          </p>
        )}
        {hosts.length > 0 && (
          <ul className="divide-y rounded-xl border bg-card">
            {hosts.map((one) => (
              <li
                key={one}
                className="flex items-center gap-3 px-4 py-2 text-sm"
              >
                <span className="min-w-0 flex-1 truncate font-mono">{one}</span>
                {writable && (
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={busy || bot.stopping}
                    aria-label={t("botPermissions.removeHost", { host: one })}
                    onClick={() =>
                      writeHosts((current) => current.filter((h) => h !== one))
                    }
                  >
                    {t("botConnectors.takeBack")}
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}
        {writable && (
          <div className="flex items-center gap-2">
            <Input
              aria-label={t("botPermissions.host")}
              value={host}
              onChange={(event) => setHost(event.target.value)}
              placeholder="example.com"
              className="max-w-xs font-mono"
            />
            <Button
              size="sm"
              disabled={busy || bot.stopping || !host.trim()}
              onClick={addHost}
            >
              {t("botPermissions.addHost")}
            </Button>
          </div>
        )}
        {writable && !bot.stopped && (
          <p className="text-xs text-muted-foreground">
            {t("botPermissions.waits")}
          </p>
        )}
      </section>
      {decisions?.organizations.map((one) => {
        const held = one.decisions.filter((d) => !d.known || !d.allow);
        return (
          <section key={one.id} className="flex flex-col gap-2">
            <h2 className="text-sm font-semibold">
              {t("botPermissions.organization", { name: one.id })}
            </h2>
            <p className="text-xs text-muted-foreground">
              {one.unknown
                ? t("botPermissions.organizationDoesNotKnow", {
                    name: one.id,
                  })
                : one.fetchedAt
                  ? t(
                      one.offline
                        ? "botPermissions.organizationOffline"
                        : "botPermissions.organizationFetched",
                      { at: formatDateTime(one.fetchedAt) },
                    )
                  : t("botPermissions.organizationNone")}
            </p>
            {held.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                {t("botPermissions.organizationDeniesNothing")}
              </p>
            ) : (
              <ul className="divide-y rounded-xl border bg-card">
                {held.map((d) => (
                  <li
                    key={`${d.action}/${d.target}`}
                    className="flex items-center gap-3 px-4 py-2 text-sm"
                  >
                    <span className="min-w-0 flex-1 truncate">
                      <span className="text-xs text-muted-foreground">
                        {t(ACTIONS[d.action as keyof typeof ACTIONS])}{" "}
                      </span>
                      <span className="font-mono">
                        {decisions.labels[d.target] ?? d.target}
                      </span>
                    </span>
                    <span className="text-xs text-danger">{d.reason}</span>
                  </li>
                ))}
              </ul>
            )}
          </section>
        );
      })}
    </div>
  );
}
