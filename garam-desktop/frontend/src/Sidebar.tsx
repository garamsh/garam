import { BrandMark } from "@garam/design/components/brand-mark";
import { Button } from "@garam/design/ui/button";
import { PanelLeftCloseIcon, SettingsIcon, StarIcon } from "lucide-react";

import { useT } from "./i18n";
import { type Org, OrgSwitcher } from "./OrgSwitcher";
import { SidebarEntry, SidebarMenu } from "./SidebarMenu";
import {
  clampWidth,
  COLLAPSE_BELOW,
  MIN_WIDTH,
  MAX_WIDTH,
  type MenuId,
  type SidebarPrefs,
  WIDTH,
  WIDTH_STEP,
} from "./sidebarPrefs";
import { Starred } from "./Starred";
import type { Star } from "./stars";

const RAIL_WIDTH = 64;

// The window's left side: the organization, the menu, what is starred,
// Settings and the account.
export function Sidebar({
  prefs,
  change,
  orgs,
  org,
  current,
  go,
  openStar,
  chooseOrg,
  orgSettings,
  joinOrg,
  settings,
  waiting,
  account,
}: {
  prefs: SidebarPrefs;
  change: (to: Partial<SidebarPrefs>) => void;
  orgs: Org[];
  org?: Org;
  // The screen shown, where it is one the sidebar names.
  current?: MenuId | "settings";
  go: (id: MenuId) => void;
  openStar: (star: Star) => void;
  chooseOrg: (id: string) => void;
  orgSettings: () => void;
  joinOrg: () => void;
  settings: () => void;
  // How many items wait in the Store.
  waiting: number;
  account: React.ReactNode;
}) {
  const t = useT();
  const compact = prefs.collapsed;
  return (
    <nav
      aria-label={t("sidebar.main")}
      style={{ width: compact ? RAIL_WIDTH : prefs.width }}
      className="relative flex shrink-0 flex-col gap-2 border-r border-sidebar-border bg-sidebar p-2 text-sidebar-foreground"
    >
      {compact && (
        <button
          type="button"
          aria-label={t("sidebar.expand")}
          onClick={() => change({ collapsed: false })}
          className="flex h-row items-center justify-center rounded-md hover:bg-sidebar-accent"
        >
          <BrandMark linkComponent={Mark} className="[&>span]:hidden" />
        </button>
      )}
      <div
        className={
          compact
            ? "flex justify-center"
            : "flex items-center justify-between gap-1"
        }
      >
        <OrgSwitcher
          orgs={orgs}
          current={org}
          compact={compact}
          choose={chooseOrg}
          settings={orgSettings}
          join={joinOrg}
        />
        {!compact && (
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("sidebar.hide")}
            title={t("sidebar.hideTitle")}
            onClick={() => change({ closed: true })}
          >
            <PanelLeftCloseIcon aria-hidden />
          </Button>
        )}
      </div>
      <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto">
        <SidebarMenu
          prefs={prefs}
          current={current === "settings" ? undefined : current}
          compact={compact}
          go={go}
          change={change}
          hasStore={org !== undefined}
          waiting={waiting}
        />
        {compact ? (
          <SidebarEntry
            label={t("sidebar.starred")}
            Icon={StarIcon}
            compact
            onClick={() => change({ collapsed: false, starredOpen: true })}
          />
        ) : (
          <Starred
            open={prefs.starredOpen}
            toggle={() => change({ starredOpen: !prefs.starredOpen })}
            go={openStar}
          />
        )}
      </div>
      <div className="flex flex-col gap-0.5 border-t border-sidebar-border pt-2">
        <SidebarEntry
          label={t("sidebar.settings")}
          Icon={SettingsIcon}
          current={current === "settings"}
          compact={compact}
          onClick={settings}
        />
        {account}
      </div>
      <ResizeHandle prefs={prefs} change={change} />
    </nav>
  );
}

// The brand's mark where it links nowhere: the button around it acts.
function Mark({
  className,
  children,
}: {
  href: string;
  className?: string;
  children: React.ReactNode;
}) {
  return <span className={className}>{children}</span>;
}

// The sidebar's right edge: dragged, double-clicked or moved with the
// arrow keys.
function ResizeHandle({
  prefs: { width, collapsed },
  change,
}: {
  prefs: SidebarPrefs;
  change: (to: Partial<SidebarPrefs>) => void;
}) {
  const t = useT();
  const shown = collapsed ? RAIL_WIDTH : width;
  // The sidebar starts at the window's left edge, so where the pointer
  // is across the window is how wide it asks the sidebar to be.
  const dragTo = (x: number) =>
    change(
      x < COLLAPSE_BELOW
        ? { collapsed: true }
        : { collapsed: false, width: clampWidth(x) },
    );
  const drag = (event: React.PointerEvent) => {
    event.preventDefault();
    const move = (to: PointerEvent) => dragTo(to.clientX);
    const stop = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", stop);
      window.removeEventListener("pointercancel", stop);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", stop);
    window.addEventListener("pointercancel", stop);
  };
  const press = (event: React.KeyboardEvent) => {
    if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
    event.preventDefault();
    const wider = event.key === "ArrowRight";
    if (collapsed) {
      if (wider) change({ collapsed: false, width: MIN_WIDTH });
    } else if (!wider && width === MIN_WIDTH) {
      change({ collapsed: true });
    } else {
      change({
        width: clampWidth(width + (wider ? WIDTH_STEP : -WIDTH_STEP)),
      });
    }
  };
  return (
    <div
      role="separator"
      aria-label={t("sidebar.resize")}
      aria-orientation="vertical"
      aria-valuenow={shown}
      aria-valuemin={RAIL_WIDTH}
      aria-valuemax={MAX_WIDTH}
      tabIndex={0}
      onPointerDown={drag}
      onDoubleClick={() => change({ collapsed: false, width: WIDTH })}
      onKeyDown={press}
      className="absolute inset-y-0 -right-1 z-10 w-2 cursor-col-resize touch-none hover:bg-sidebar-ring/40 focus-visible:bg-sidebar-ring focus-visible:outline-none"
    />
  );
}
