import {
  SettingsList,
  SettingsRow,
  SettingsSection,
} from "@garam/design/settings/frame";

import { Kind, type Participant } from "../core/hub";
import { useT } from "../i18n";
import { loginPlaceOf, PlaceLabel } from "./secretPlace";
import { WorkspaceKind } from "../bots/workspaceKind";

// The engine whose login lives in a bot's Claude account, which a bot
// that names none runs on.
export const CLAUDE = "claude-code";

// The bots that sign in to Claude Code, each with where its login
// lives. garam holds no login, so a place is all there is to show.
export function ClaudeLogins({
  participants,
  kindOf,
}: {
  participants: Participant[];
  kindOf: (bot: string) => WorkspaceKind | undefined;
}) {
  const t = useT();
  const bots = participants.filter(
    (p) => p.kind === Kind.KindBot && (p.harness || CLAUDE) === CLAUDE,
  );
  if (bots.length === 0) return null;
  return (
    <SettingsSection title={t("secrets.login")}>
      <p className="text-sm text-muted-foreground">{t("secrets.loginAbout")}</p>
      <SettingsList label={t("secrets.login")}>
        {bots.map((bot) => (
          <li key={bot.id}>
            <SettingsRow title={bot.name}>
              <PlaceLabel place={loginPlaceOf(kindOf(bot.id))} />
            </SettingsRow>
          </li>
        ))}
      </SettingsList>
    </SettingsSection>
  );
}
