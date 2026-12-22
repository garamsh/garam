import type { T } from "../env/env";
import type { Page } from "../port/model";
import type { PaletteCommand } from "./palette";

// The palette's commands for drawers (ADR-0388 decision 3), the path to
// them that is always in sight. `current` is the page open, where the
// person may change it and its kind may be marked.
export function drawerCommands(
  t: T,
  current: Page | null,
  actions: {
    newDrawer: () => void;
    setDrawer: (id: string, on: boolean) => void;
  },
): PaletteCommand[] {
  const make: PaletteCommand = {
    id: "new-drawer",
    label: t("drawer.new"),
    run: actions.newDrawer,
  };
  if (!current || current.parent !== null) return [make];
  const on = !current.drawer;
  return [
    make,
    {
      id: "mark-drawer",
      label: t(on ? "makeDrawer" : "makePage"),
      run: () => actions.setDrawer(current.id, on),
    },
  ];
}
