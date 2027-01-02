import { MissingEngine } from "../auth/EngineInstall";
import type { Engine } from "../core/place";
import { engineCard } from "../engines/card";
import { type FetchPort, GetEngine } from "../engines/GetEngine";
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
  port,
  kept,
  onFetching,
}: {
  port: FetchPort;
  // Where the name of a bot waits for an engine: whether one is being
  // fetched.
  kept?: "kept" | "fetching";
  onFetching?: (id: string, fetching: boolean) => void;
  catalog: Engine[];
  engine: Engine | undefined;
  // The bot works apart from this PC, whose programs it does not run.
  apart: boolean;
  openLink?: (url: string) => void;
  onCheck: () => unknown;
}) {
  const t = useT();
  const none = noEngine(catalog);
  // Where garam fetches the engines, opencode has no row here.
  const toGet = apart
    ? []
    : catalog.filter(
        (each) =>
          each.fetched &&
          !each.installed &&
          (each.id === "claude-code" || (none && each.id === "codex")),
      );
  const lacked = apart
    ? []
    : catalog.filter(
        (each) =>
          !each.fetched &&
          !each.installed &&
          (each.id === "claude-code" ||
            (none && (each.id === "codex" || each.id === "opencode")) ||
            (each.id === "opencode" && (each.elsewhere || each.advice))),
      );
  // The place that holds the bots is of an earlier release, which
  // fetches none.
  const old = toGet.length > 0 && toGet.every((each) => each.unfetchable);
  return (
    <>
      {engine && (
        <p className="text-sm">{t("newBot.runsOn", { engine: engine.name })}</p>
      )}
      {none && toGet.length > 0 && (
        <p role="status" className="text-sm">
          {t(
            old
              ? "getEngine.update"
              : kept === "fetching"
                ? "getEngine.thenSignIn"
                : kept
                  ? "getEngine.nameKept"
                  : "getEngine.one",
          )}
        </p>
      )}
      {(old && none ? [] : toGet).map((each) => (
        <GetEngine
          key={each.id}
          port={port}
          engine={each}
          onInstalled={onCheck}
          onFetching={onFetching}
          frame={engineCard}
        />
      ))}
      {lacked.map((each) => (
        <MissingEngine
          key={each.id}
          engine={each}
          openLink={openLink}
          onCheck={async () => {
            try {
              await onCheck();
            } catch (error) {
              console.error("read the engines again", error);
            }
          }}
        />
      ))}
    </>
  );
}
