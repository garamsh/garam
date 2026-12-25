import { MonitorIcon, ServerIcon } from "lucide-react";
import type { ComponentProps, ReactNode, Ref } from "react";

import { PanelFrame, PanelHead } from "../chat/panel";
import { useEnv } from "./env";

// A PC, or a cluster of the organization.
export type Place = "pc" | "cluster";

const PLACE_ICONS = {
  pc: MonitorIcon,
  cluster: ServerIcon,
};

// Where a bot runs, as one small tag. The app words it.
export function PlaceTag({
  place,
  label,
  title,
}: {
  place: Place;
  label: string;
  title?: string;
}) {
  const Icon = PLACE_ICONS[place];
  return (
    <span
      title={title}
      data-place={place}
      className="inline-flex min-h-5 max-w-full min-w-0 items-center gap-1 rounded-[0.625rem] bg-muted px-2 text-xs font-medium text-muted-foreground"
    >
      <Icon aria-hidden className="size-3 shrink-0" />
      {/* A narrow screen gives a long name a second line. */}
      <span className="line-clamp-2 wrap-anywhere sm:line-clamp-1">
        {label}
      </span>
    </span>
  );
}

// The panel a bot's profile fills (ADR-0365): the frame a chat's panel
// has, its head over what the app says of the bot. What gives it focus
// and takes Escape are the app's.
export function ProfilePanel({
  name,
  close,
  bodyRef,
  children,
  ...aside
}: Omit<ComponentProps<typeof PanelFrame>, "children" | "resizeLabel"> & {
  name: string;
  close: () => void;
  // The part that scrolls.
  bodyRef?: Ref<HTMLDivElement>;
  children: ReactNode;
}) {
  const { t } = useEnv();
  return (
    <PanelFrame
      {...aside}
      tabIndex={-1}
      aria-label={t("botProfile.label", { name })}
      resizeLabel={t("botProfile.resize")}
    >
      <PanelHead
        title={t("botProfile.title")}
        close={close}
        closeLabel={t("botProfile.close")}
      />
      <div ref={bodyRef} className="min-h-0 flex-1 overflow-y-auto">
        {children}
      </div>
    </PanelFrame>
  );
}

// The top of a profile: the bot drawn large, its name, how it is and
// where it runs, what else the app says of it, and what can be done
// with it.
export function ProfileTop({
  avatar,
  name,
  state,
  place,
  actions,
  children,
}: {
  avatar: ReactNode;
  name: string;
  state: ReactNode;
  place?: ReactNode;
  actions?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <div className="flex flex-col items-center gap-1.5 border-b px-5 pt-5 pb-4 text-center">
      {avatar}
      <h2 className="mt-1 text-lg font-semibold wrap-anywhere">{name}</h2>
      <div className="flex max-w-full flex-wrap items-center justify-center gap-2 text-[13px] text-muted-foreground">
        {state}
        {place}
      </div>
      {children}
      {actions && (
        <div className="mt-2 flex flex-wrap justify-center gap-2">
          {actions}
        </div>
      )}
    </div>
  );
}
