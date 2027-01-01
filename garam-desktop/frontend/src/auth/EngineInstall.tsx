import { Button } from "@garam/design/ui/button";

import { useState } from "react";

import type { Engine } from "../core/place";
import { useT } from "../i18n";

// Claude Code's own installer and its guide. It puts the command in
// ~/.local/bin, where the PC's service looks for it.
export const CLAUDE_INSTALL = "curl -fsSL https://claude.ai/install.sh | bash";
export const CLAUDE_GUIDE = "https://code.claude.com/docs/en/setup";

export const CODEX_GUIDE = "https://developers.openai.com/codex/cli";

// opencode's own installer and its guide. It puts the command in
// ~/.opencode/bin, the one place below a home the PC's service takes it
// from.
export const OPENCODE_INSTALL = "curl -fsSL https://opencode.ai/install | bash";
export const OPENCODE_GUIDE = "https://opencode.ai/docs";

// The npm package each command of Codex comes in. The install is the
// whole system's: a bot's workspace finds nothing in the home folder.
const CODEX_PACKAGES: Record<string, string> = {
  codex: "@openai/codex",
  "codex-acp": "@agentclientprotocol/codex-acp",
};

// Installs what of Codex this PC lacks, and no more.
export const codexInstall = (missing: string[]) =>
  `sudo npm install -g ${missing
    .flatMap((name) => CODEX_PACKAGES[name] ?? [])
    .join(" ")}`;

// What a PC without an engine shows where a sign-in would be: how to
// install it, and no button that would run it. Without a command and a
// guide it is Claude Code's.
export function EngineInstall({
  openLink,
  about,
  command = CLAUDE_INSTALL,
  guide = CLAUDE_GUIDE,
  onCheck,
}: {
  // Opens the guide, where the screen can open an address.
  openLink?: (url: string) => void;
  // What this screen says of the missing install.
  about: string;
  command?: string;
  guide?: string;
  // Reads the PC again; the button waits for what it answers.
  onCheck: () => unknown;
}) {
  const t = useT();
  const [checking, setChecking] = useState(false);
  const check = async () => {
    setChecking(true);
    try {
      await onCheck();
    } finally {
      setChecking(false);
    }
  };
  return (
    <div role="status" className="flex flex-col gap-2 text-sm">
      <p>{about}</p>
      <p>{t("claude.installRun")}</p>
      <code className="select-all break-all rounded bg-muted px-2 py-1 font-mono text-xs">
        {command}
      </code>
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          size="sm"
          disabled={checking}
          onClick={() => void check()}
        >
          {checking ? t("claude.checking") : t("claude.checkAgain")}
        </Button>
        {openLink && (
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => openLink(guide)}
          >
            {t("claude.installGuide")}
          </Button>
        )}
      </div>
    </div>
  );
}

// What is said of an engine that is on this PC where no bot uses it, or
// at its installer's place and refused, and nothing for one that is
// neither.
export const unusableKey = (engine: Engine) =>
  engine.advice === "reinstall"
    ? "engine.opencodeReinstall"
    : engine.advice === "install"
      ? "engine.opencodeElsewhere"
      : engine.elsewhere
        ? "engine.elsewhere"
        : undefined;

// The install of a catalog engine this PC lacks, Claude Code, Codex or
// opencode.
export function MissingEngine({
  engine,
  openLink,
  onCheck,
}: {
  engine: Engine;
  openLink?: (url: string) => void;
  onCheck: () => unknown;
}) {
  const t = useT();
  const claude = engine.id === "claude-code";
  const opencode = engine.id === "opencode";
  const named = { engine: engine.name };
  const unusable = unusableKey(engine);
  return (
    <EngineInstall
      openLink={openLink}
      about={
        unusable
          ? t(unusable, named)
          : claude
            ? t("claude.notInstalled")
            : t("engine.missingHere", named)
      }
      command={
        claude
          ? CLAUDE_INSTALL
          : opencode
            ? OPENCODE_INSTALL
            : codexInstall(engine.missing ?? [])
      }
      guide={claude ? CLAUDE_GUIDE : opencode ? OPENCODE_GUIDE : CODEX_GUIDE}
      onCheck={onCheck}
    />
  );
}
