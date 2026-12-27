import {
  SETTINGS_BOX,
  SettingsButton,
  SettingsFailure,
  SettingsSection,
  SettingsEmpty,
} from "@garam/design/settings/frame";
import { useEffect, useState } from "react";

import { type HubCore, Kind, type Participant, SecretKind } from "../core/hub";
import { useT } from "../i18n";
import type { Core } from "../core/place";
import { nameOf } from "../lib/names";
import { isOf, SiteAddressNotice, says } from "../inbox/SiteAddress";
import { usePolled } from "../lib/usePolled";
import { WorkspaceKind, worksApart } from "../bots/workspaceKind";
import { NewSecretForm } from "./NewSecretForm";
import { SecretCard } from "./SecretCard";
import { ClaudeLogins } from "./ClaudeLogins";
import { OrganizationKeys } from "./OrganizationKeys";

// The engine that signs in with a Google login alone and cannot be
// pointed at a model API, so no model key reaches a bot on it.
const ANTIGRAVITY = "antigravity";

// The owner's secrets: each one's name, the sites its value may go to
// and the bots given it. A value goes in once and is never read back.
export function Secrets({
  core,
}: {
  core: HubCore &
    Pick<Core, "workspaceDefault" | "registrations" | "organizations">;
}) {
  const t = useT();
  const { data: secrets, failure, refresh } = usePolled(core.secrets);
  const { data: participants } = usePolled(core.participants);
  const { data: addresses, refresh: readAddresses } = usePolled(
    core.siteAddresses,
  );
  const waiting = (addresses ?? []).filter(says);
  const names = nameOf(participants);
  const [adding, setAdding] = useState(false);
  // Where a bot with no kind of its own works.
  const [fallback, setFallback] = useState<WorkspaceKind>();
  useEffect(() => {
    core.workspaceDefault().then(setFallback, () => {});
  }, [core]);
  // Where the bot works: its own kind, or the PC's default where it
  // names none, which is unknown until the default is known.
  const kindOf = (bot: string): WorkspaceKind | undefined =>
    participants?.find((p) => p.id === bot)?.workspaceKind || fallback;
  // The bots no model key can reach: the ones on a harness that signs
  // in on its own and cannot be pointed at a model API.
  const bots = (participants ?? []).filter((p) => p.kind === Kind.KindBot);
  const { data: registrations } = usePolled(core.registrations);
  const { data: overview } = usePolled(core.organizations);
  // The organization each registered bot works, or worked, for.
  const orgs = new Map(
    (registrations ?? [])
      .filter((each) => each.bot)
      .map((each) => [each.bot, each.organization]),
  );
  // A bot's name, with what tells it from another of the same name.
  const orgName = (id: string) =>
    overview?.joined?.find((each) => each.id === id)?.name ?? id;
  const told = (bot: Participant) => {
    const org = orgs.get(bot.id);
    return org ? orgName(org) : bot.role;
  };
  const labels = new Map(
    bots.map((bot) => {
      const same = bots.filter((each) => each.name === bot.name);
      if (same.length < 2) return [bot.id, bot.name];
      const more = told(bot);
      const alike = same.filter((each) => told(each) === more).length > 1;
      const parts = [bot.name, more, alike || !more ? bot.id : ""];
      return [bot.id, parts.filter(Boolean).join(" · ")];
    }),
  );
  // Those a secret can be given to. The daemon puts no model key into a
  // bot's own workspace, and the hub gives a bot of an organization no
  // HTTP secret of the owner's.
  const takers = (kind: SecretKind) =>
    bots.filter((bot) => {
      if (kind === SecretKind.KindModel) {
        const where = kindOf(bot.id);
        return where !== undefined && !worksApart(where);
      }
      return registrations !== undefined && !orgs.has(bot.id);
    });
  const noKeyBots = (participants ?? [])
    .filter((p) => p.kind === Kind.KindBot && p.harness === ANTIGRAVITY)
    .map((p) => names(p.id));

  return (
    <SettingsSection
      id="secrets"
      title={t("secrets.title")}
      action={
        !adding && (
          <SettingsButton onClick={() => setAdding(true)}>
            {t("secrets.new")}
          </SettingsButton>
        )
      }
    >
      <p className="text-sm text-muted-foreground">{t("secrets.kept")}</p>
      {failure && (
        <SettingsFailure>
          {t("secrets.unreadable", { reason: failure })}
        </SettingsFailure>
      )}
      {/* A service of this PC's settings has no secret here. */}
      {waiting
        .filter(
          (one) =>
            secrets && !secrets.some((each) => isOf(one, each.sites ?? [])),
        )
        .map((one) => (
          <div key={one.host} className={`${SETTINGS_BOX} px-4.5 py-3`}>
            <SiteAddressNotice core={core} one={one} done={readAddresses} />
          </div>
        ))}
      {adding && (
        <NewSecretForm
          core={core}
          added={() => {
            setAdding(false);
            refresh();
          }}
          cancel={() => setAdding(false)}
        />
      )}
      {secrets?.length === 0 && (
        <SettingsEmpty>{t("secrets.none")}</SettingsEmpty>
      )}
      {secrets?.map((secret) => (
        <SecretCard
          key={secret.id}
          core={core}
          secret={secret}
          names={names}
          noKeyBots={noKeyBots}
          bots={takers(secret.kind)}
          labels={labels}
          secrets={secrets ?? []}
          waiting={waiting.filter((one) => isOf(one, secret.sites ?? []))}
          readAddresses={readAddresses}
          changed={refresh}
        />
      ))}
      <ClaudeLogins participants={participants ?? []} kindOf={kindOf} />
      <OrganizationKeys read={core.orgKeys} />
    </SettingsSection>
  );
}
