import { MissingEngine } from "../auth/EngineInstall";
import type { Engine } from "../core/place";
import { useT } from "../i18n";

// Whether the catalog was read and holds no engine this PC can run.
export const noEngine = (catalog: Engine[]) =>
  catalog.length > 0 && !catalog.some((each) => each.installed);

// What a card that makes a bot says of its engine: the one the bot is
// made on, by name, and how to install Claude Code where this PC lacks
// it, Codex and opencode too where it holds no engine at all, and
// opencode where it is here but no bot can use it.
export function NewBotEngine({
  catalog,
  engine,
  apart,
  openLink,
  onCheck,
}: {
  catalog: Engine[];
  engine: Engine | undefined;
  // The bot works apart from this PC, whose programs it does not run.
  apart: boolean;
  openLink?: (url: string) => void;
  onCheck: () => unknown;
}) {
  const t = useT();
  const none = noEngine(catalog);
  const lacked = apart
    ? []
    : catalog.filter(
        (each) =>
          !each.installed &&
          (each.id === "claude-code" ||
            (none && (each.id === "codex" || each.id === "opencode")) ||
            (each.id === "opencode" && (each.elsewhere || each.advice))),
      );
  return (
    <>
      {engine && (
        <p className="text-sm">{t("newBot.runsOn", { engine: engine.name })}</p>
      )}
      {lacked.map((each) => (
        <MissingEngine
          key={each.id}
          engine={each}
          openLink={openLink}
          onCheck={onCheck}
        />
      ))}
    </>
  );
}
