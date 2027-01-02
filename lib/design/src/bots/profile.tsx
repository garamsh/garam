import { ChevronLeftIcon, MonitorIcon, ServerIcon } from "lucide-react";
import { type ComponentProps, type ReactNode, type Ref, useState } from "react";

import { PanelFrame, PanelHead } from "../chat/panel";
import { PAGE_TAB, PAGE_TABS } from "../components/page-tabs";
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "../ui/breadcrumb";
import { Button } from "../ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../ui/tabs";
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
      className="inline-flex min-h-5 max-w-full min-w-0 items-center gap-1 rounded-xl bg-muted px-2 text-xs font-medium text-muted-foreground"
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
      <div className="flex max-w-full flex-wrap items-center justify-center gap-2 text-xs text-muted-foreground">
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

export type BotTab = "doing" | "inbox" | "automations" | "skills" | "settings";

// A bot's own page: its head, and under it the tabs. What each tab holds
// is the app's.
export function BotPage({
  avatar,
  name,
  mark,
  about,
  back,
  actions,
  more,
  doing,
  inbox,
  automations,
  skills,
  settings,
  tab,
  show,
}: {
  // The bot drawn at 52 pixels.
  avatar: ReactNode;
  name: string;
  // What the app marks the name with, beside the head's.
  mark?: ReactNode;
  about?: string;
  // The screen above this one.
  back?: { label: string; go: () => void };
  // What can be done with the bot, at the head's end.
  actions?: ReactNode;
  // The bot's menu, on the narrow screen's bar.
  more?: ReactNode;
  doing: ReactNode;
  // The tab of what the bot was written, where the app holds that.
  inbox?: ReactNode;
  // The tab of what starts the bot by itself, where the app has one.
  automations?: (counted: (count: number) => void) => ReactNode;
  // Drawn while another tab shows too, and says how many it lists. No
  // tab where an app lists them with what the bot is doing.
  skills?: (counted: (count: number) => void) => ReactNode;
  settings: ReactNode;
  // The tab that shows, where the app keeps that.
  tab?: BotTab;
  show?: (tab: BotTab) => void;
}) {
  const { t } = useEnv();
  const [own, setOwn] = useState<BotTab>("doing");
  const [count, setCount] = useState<number>();
  const [automationCount, setAutomationCount] = useState<number>();
  const counts = { skills: count, automations: automationCount };
  const tabs: BotTab[] = [
    "doing",
    ...(inbox ? (["inbox"] as const) : []),
    ...(automations ? (["automations"] as const) : []),
    ...(skills ? (["skills"] as const) : []),
    "settings",
  ];
  const here = tab ?? own;
  const move = (next: string) => (show ?? setOwn)(next as BotTab);
  return (
    <div className="px-4 pb-16 md:px-10 md:pt-10">
      <div className="mx-auto w-full max-w-220">
        {back && (
          <>
            <div className="-mx-4 flex h-13 items-center gap-1.5 border-b pr-1.5 pl-1 md:hidden">
              <Button
                variant="ghost"
                size="icon"
                className="size-11"
                aria-label={back.label}
                onClick={back.go}
              >
                <ChevronLeftIcon aria-hidden />
              </Button>
              <span className="min-w-0 flex-1 truncate text-base font-semibold">
                {name}
              </span>
              {more}
            </div>
            <Breadcrumb className="mb-3 max-md:hidden">
              <BreadcrumbList>
                <BreadcrumbItem>
                  <BreadcrumbLink asChild>
                    <button type="button" onClick={back.go}>
                      {back.label}
                    </button>
                  </BreadcrumbLink>
                </BreadcrumbItem>
                <BreadcrumbSeparator />
                <BreadcrumbItem>
                  <BreadcrumbPage>{name}</BreadcrumbPage>
                </BreadcrumbItem>
              </BreadcrumbList>
            </Breadcrumb>
          </>
        )}
        <header className="mb-4 flex flex-wrap items-center gap-3 max-md:my-4">
          {avatar}
          <div className="min-w-0 flex-1 basis-40">
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="screen-title break-words md:leading-8">{name}</h1>
              {mark}
            </div>
            {about && (
              <p className="text-sm break-words text-muted-foreground">
                {about}
              </p>
            )}
          </div>
          {actions}
        </header>
        <Tabs value={here} onValueChange={move} className="gap-6 max-md:gap-4">
          <TabsList variant="line" className={PAGE_TABS}>
            {tabs.map((one) => (
              <TabsTrigger key={one} value={one} className={PAGE_TAB}>
                {t(`botProfile.${one}`)}
                {(one === "skills" || one === "automations") &&
                  counts[one] !== undefined &&
                  ` ${counts[one]}`}
              </TabsTrigger>
            ))}
          </TabsList>
          <TabsContent value="doing">{doing}</TabsContent>
          {inbox && <TabsContent value="inbox">{inbox}</TabsContent>}
          {automations && (
            <TabsContent
              value="automations"
              forceMount
              hidden={here !== "automations"}
            >
              {automations(setAutomationCount)}
            </TabsContent>
          )}
          {/* Kept while hidden, so that the tab has its count. */}
          {skills && (
            <TabsContent value="skills" forceMount hidden={here !== "skills"}>
              {skills(setCount)}
            </TabsContent>
          )}
          {/* Kept while hidden, so that an edit not yet saved survives. */}
          <TabsContent value="settings" forceMount hidden={here !== "settings"}>
            {settings}
          </TabsContent>
        </Tabs>
      </div>
    </div>
  );
}
