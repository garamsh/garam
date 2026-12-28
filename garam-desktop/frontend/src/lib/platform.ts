import { createContext, useContext } from "react";

import type { Word } from "../messages.en";
import { useT } from "../i18n";

// What the core says this computer runs.
export interface Platform {
  // "linux", "darwin" or "windows".
  os: string;
  botsHere: boolean;
  // Why this computer runs no bot; empty where it does.
  noBots: string;
}

export const LINUX: Platform = { os: "linux", botsHere: true, noBots: "" };

export const PlatformContext = createContext<Platform>(LINUX);

export const usePlatform = () => useContext(PlatformContext);

export const useBotsHere = () => usePlatform().botsHere;

// The sentence for each reason, by the name the screen gives the
// computer.
const REASONS: Record<string, { mac: Word; pc: Word }> = {
  notYet: { mac: "shell.noBots.notYetMac", pc: "shell.noBots.notYetPc" },
};

// The one sentence that says why bots cannot run here; absent where
// they can.
export function useNoBotsLine(): string | undefined {
  const t = useT();
  const { os, botsHere, noBots } = usePlatform();
  if (botsHere) return undefined;
  const words = REASONS[noBots] ?? REASONS.notYet!;
  return t(os === "darwin" ? words.mac : words.pc);
}
