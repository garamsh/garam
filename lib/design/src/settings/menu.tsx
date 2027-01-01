import { useState } from "react";

import { Rows } from "../components/rows-loading";
import { MenuEntry, MenuGroup } from "../menu/entry";
import type { MenuPlace } from "../menu/place";
import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "../ui/command";
import { useEnv } from "./env";
import {
  MINE,
  ORGANIZATION,
  SECTION_ICONS,
  SECTION_WORDS,
  type SettingsKey,
} from "./sections";

// What the settings' menu stands on: the screens the app draws, the one
// shown, and where each leads.
export interface SettingsNav {
  // A screen left out has no row. The organization's group goes with
  // the last of its screens.
  screens: readonly SettingsKey[];
  current?: SettingsKey;
  // Which of the organization's screens there are is still being read.
  reading?: boolean;
  to: (key: SettingsKey) => MenuPlace;
}

// The rows of the settings' menu, in the menu entered (ADR-0423).
export function SettingsEntries({
  screens,
  current,
  reading = false,
  to,
}: SettingsNav) {
  const { t } = useEnv();
  const group = (
    label: string,
    keys: readonly SettingsKey[],
    spacing = "pb-2",
  ) => {
    const drawn = keys.filter((key) => screens.includes(key));
    if (drawn.length === 0) return null;
    return (
      <div className={spacing}>
        <MenuGroup label={label} spaced>
          {drawn.map((key) => (
            <MenuEntry
              key={key}
              {...to(key)}
              icon={SECTION_ICONS[key]}
              label={t(SECTION_WORDS[key])}
              current={key === current}
            />
          ))}
        </MenuGroup>
      </div>
    );
  };
  return (
    <>
      {/* The organization's screens stand apart from one's own. */}
      {group(t("prefs.mine"), MINE, "pb-4")}
      {reading ? (
        <MenuGroup label={t("prefs.organization")}>
          <li className="px-2">
            <Rows label={t("prefs.reading")} rows={3} avatar={false} />
          </li>
        </MenuGroup>
      ) : (
        group(t("prefs.organization"), ORGANIZATION)
      )}
    </>
  );
}

// A row of a screen, as looking for it names it.
export interface FindRow {
  screen: SettingsKey;
  // The row's `data-setting`.
  row: string;
  label: string;
}

// Looking through the settings: the screens' names and their rows'.
export function SettingsFind({
  open,
  onOpenChange,
  screens,
  rows,
  pick,
  more = [],
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  screens: readonly SettingsKey[];
  rows: readonly FindRow[];
  pick: (screen: SettingsKey, row?: string) => void;
  // What is found beside the screens and their rows, under any of its
  // words.
  more?: readonly { label: string; words: string[]; run: () => void }[];
}) {
  const { t } = useEnv();
  const [query, setQuery] = useState("");
  const change = (next: boolean) => {
    if (!next) setQuery("");
    onOpenChange(next);
  };
  const found: { screen: SettingsKey; row?: string; label: string }[] = [
    ...screens.map((screen) => ({ screen, label: t(SECTION_WORDS[screen]) })),
    ...rows.filter((row) => screens.includes(row.screen)),
  ];
  return (
    <CommandDialog
      open={open}
      onOpenChange={change}
      title={t("prefs.find")}
      description={t("prefs.find")}
    >
      <Command label={t("prefs.find")}>
        <CommandInput
          value={query}
          onValueChange={setQuery}
          placeholder={t("prefs.find")}
        />
        <CommandList>
          <CommandEmpty>{t("prefs.findNone")}</CommandEmpty>
          <CommandGroup>
            {found.map((one) => (
              <CommandItem
                key={`${one.screen}:${one.row ?? ""}`}
                // Two rows may share a name, so the value names both.
                value={`${one.screen}:${one.row ?? ""}`}
                keywords={[one.label, t(SECTION_WORDS[one.screen])]}
                onSelect={() => {
                  change(false);
                  pick(one.screen, one.row);
                }}
              >
                <span className="truncate">{one.label}</span>
                {one.row && (
                  <span className="ml-auto text-xs text-muted-foreground">
                    {t(SECTION_WORDS[one.screen])}
                  </span>
                )}
              </CommandItem>
            ))}
            {more.map((one) => (
              <CommandItem
                key={one.label}
                value={`more:${one.label}`}
                keywords={[one.label, ...one.words]}
                onSelect={() => {
                  change(false);
                  one.run();
                }}
              >
                <span className="truncate">{one.label}</span>
              </CommandItem>
            ))}
          </CommandGroup>
        </CommandList>
      </Command>
    </CommandDialog>
  );
}
