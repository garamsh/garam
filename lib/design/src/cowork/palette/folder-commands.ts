import type { T } from "../env/env";
import type { Page } from "../port/model";
import type { PaletteCommand } from "./palette";

// The palette's commands for folders (ADR-0388 decision 3), the path to
// them that is always in sight. `current` is the page open, where the
// person may change it and its kind may be marked.
export function folderCommands(
  t: T,
  current: Page | null,
  actions: {
    newFolder: () => void;
    setFolder: (id: string, on: boolean) => void;
  },
): PaletteCommand[] {
  const make: PaletteCommand = {
    id: "new-folder",
    label: t("folder.new"),
    run: actions.newFolder,
  };
  if (!current || current.parent !== null) return [make];
  const on = !current.folder;
  return [
    make,
    {
      id: "mark-folder",
      label: t(on ? "makeFolder" : "makePage"),
      run: () => actions.setFolder(current.id, on),
    },
  ];
}
