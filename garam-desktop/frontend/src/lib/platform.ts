import {
  createContext,
  createElement,
  type ReactNode,
  useContext,
  useEffect,
  useState,
} from "react";

import type { Word } from "../messages.en";
import { useT } from "../i18n";

// What the core says this computer runs.
export interface Platform {
  // "linux", "darwin" or "windows".
  os: string;
  botsHere: boolean;
  // Why this computer runs no bot; empty where it does.
  noBots: string;
  // The bots run in a space apart from this computer's own files and
  // services (ADR-0477).
  botsApart?: boolean;
  // The system's version, said where it is why no bot runs.
  version?: string;
}

export const LINUX: Platform = { os: "linux", botsHere: true, noBots: "" };

export const PlatformContext = createContext<Platform>(LINUX);

export interface PlatformSource {
  platform: () => Promise<Platform>;
  // Calls changed each time what platform answers may be another, and
  // returns what ends that.
  onPlatformChanged: (changed: () => void) => () => void;
}

// Provides first, and what the core says after each change: a Mac comes
// to run bots, and runs none any more, while the window is open.
export function PlatformProvider({
  source,
  first,
  children,
}: {
  source: PlatformSource;
  first: Platform;
  children?: ReactNode;
}) {
  const [platform, setPlatform] = useState(first);
  useEffect(() => {
    let current = true;
    // The answer of a later ask is not replaced by that of an earlier one.
    let asked = 0;
    const read = () => {
      const ask = ++asked;
      source.platform().then(
        (now) => current && ask === asked && setPlatform(now),
        (error: unknown) =>
          console.error("what this computer runs is not known", error),
      );
    };
    const off = source.onPlatformChanged(read);
    // One may have changed since first was asked.
    read();
    return () => {
      current = false;
      off();
    };
  }, [source]);
  return createElement(PlatformContext.Provider, { value: platform }, children);
}

export const usePlatform = () => useContext(PlatformContext);

export const useBotsHere = () => usePlatform().botsHere;

// The sentence for each reason, by the name the screen gives the
// computer.
const REASONS: Record<string, { mac: Word; pc: Word }> = {
  notYet: { mac: "shell.noBots.notYetMac", pc: "shell.noBots.notYetPc" },
  notSetUp: { mac: "shell.noBots.notSetUp", pc: "shell.noBots.notSetUp" },
  chip: { mac: "shell.noBots.chip", pc: "shell.noBots.chip" },
  memory: { mac: "shell.noBots.memory", pc: "shell.noBots.memory" },
  oldSystem: { mac: "shell.noBots.oldSystem", pc: "shell.noBots.oldSystem" },
};

// The one sentence that says why bots cannot run here; absent where
// they can.
export function useNoBotsLine(): string | undefined {
  const t = useT();
  const { os, botsHere, noBots, version = "" } = usePlatform();
  if (botsHere) return undefined;
  const words = REASONS[noBots] ?? REASONS.notYet!;
  return t(os === "darwin" ? words.mac : words.pc, { version });
}
