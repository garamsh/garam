import { CheckIcon, SearchIcon } from "lucide-react";
import { useState } from "react";

import { Rows } from "../components/rows-loading";
import { cn } from "../lib/class-names";
import {
  SettingsButton,
  SettingsEmpty,
  SettingsFailure,
  SETTINGS_FIELD,
} from "../settings/frame";
import { Button } from "../ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "../ui/dialog";
import { Input } from "../ui/input";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../ui/tabs";
import { useEnv } from "./env";
import type { Origin } from "./library-port";
import { SkillRow, SkillTag } from "./rows";
import { SkillView } from "./skill-view";

// What a row of the window opens: the text a person sees before they
// add it.
export interface Shown {
  name: string;
  summary: string;
  body: string;
  origin: Origin;
  left?: number;
  unchecked?: boolean;
  // Why it cannot be added now.
  blocked?: string;
  // What adding it changes besides.
  note?: string;
  add: () => Promise<unknown>;
}

export interface Pick {
  key: string;
  name: string;
  summary: string;
  public?: boolean;
  // The organization's name, for one of its own.
  org?: string;
  added?: boolean;
  // Absent where the app cannot show this skill's text.
  show?: () => Promise<Shown | undefined>;
}

export interface PickTab {
  id: string;
  label: string;
  picks: Pick[];
  // Its list was never read, which an empty one is not.
  unread?: boolean;
}

// The window skills are picked from. Nothing is added from a row: a row
// opens the text, and the text is added.
export function PickDialog({
  title,
  tabs,
  loading,
  failure,
  write,
  added,
  close,
}: {
  title: string;
  tabs: PickTab[];
  loading?: boolean;
  // Why something of the window could not be read.
  failure?: string;
  // Writes a new one.
  write?: () => void;
  // A skill was added, or found to have changed: read again.
  added: () => void;
  close: () => void;
}) {
  const { t, why, stale } = useEnv();
  const [chosen, setChosen] = useState<string>();
  const [search, setSearch] = useState("");
  const [shown, setShown] = useState<Shown>();
  const [busy, setBusy] = useState(false);
  const [said, setSaid] = useState<{ moved?: boolean; failed?: string }>({});
  const tab = tabs.find((one) => one.id === chosen) ?? tabs[0];
  const failed = (error: unknown) =>
    setSaid({ failed: t("skills.failed", { reason: why(error) }) });
  const open = (pick: Pick) => {
    setSaid({});
    pick.show!().then(setShown, failed);
  };
  const back = () => {
    setShown(undefined);
    setSaid({});
  };
  const add = () => {
    setBusy(true);
    setSaid({});
    shown!
      .add()
      .then(
        () => {
          added();
          setShown(undefined);
        },
        (error: unknown) => {
          if (!stale(error)) return failed(error);
          added();
          setShown(undefined);
          setSaid({ moved: true });
        },
      )
      .then(() => setBusy(false));
  };
  const words = search.trim().toLowerCase();
  const notices = (
    <>
      {said.moved && (
        <p role="status" className="mt-3 text-sm text-warn">
          {t("skills.apply.moved")}
        </p>
      )}
      {(said.failed ?? failure) && (
        <div className="mt-3">
          <SettingsFailure>{said.failed ?? failure}</SettingsFailure>
        </div>
      )}
    </>
  );
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent className="flex max-h-[calc(100dvh-2rem)] min-w-0 flex-col gap-0 px-6 py-5 sm:max-w-160 max-md:top-auto max-md:bottom-0 max-md:left-0 max-md:max-w-full max-md:translate-x-0 max-md:translate-y-0 max-md:px-4 max-md:pb-6">
        <DialogTitle className="pr-8 text-lg font-[650] break-words break-keep">
          {title}
        </DialogTitle>
        <DialogDescription className="sr-only">{title}</DialogDescription>
        {shown ? (
          <div className="min-h-0 flex-1 overflow-y-auto">
            <SkillView
              className="pt-3 pb-1"
              crumbs={[{ label: tab?.label ?? title, go: back }]}
              name={shown.name}
              summary={shown.summary}
              body={shown.body}
              origin={shown.origin}
              left={shown.left}
              unchecked={shown.unchecked}
              action={
                <Button
                  disabled={busy || !!shown.blocked}
                  onClick={add}
                  className="h-9 rounded-row px-3 font-[550]"
                >
                  {t("library.add")}
                </Button>
              }
              notice={
                <>
                  {shown.blocked && (
                    <p className="mt-3 text-sm text-warn">{shown.blocked}</p>
                  )}
                  {shown.note && (
                    <p className="mt-3 text-sm text-warn">{shown.note}</p>
                  )}
                  {notices}
                </>
              }
            />
          </div>
        ) : (
          <>
            <div className="relative mt-4">
              <SearchIcon
                aria-hidden
                className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
              />
              <Input
                type="search"
                aria-label={t("library.search")}
                placeholder={t("library.search")}
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                className={cn(
                  SETTINGS_FIELD,
                  "h-8 rounded-lg pl-9 max-md:h-10",
                )}
              />
            </div>
            {notices}
            {loading && !tabs.length && (
              <div className="mt-3">
                <Rows label={t("skills.reading")} avatar={false} />
              </div>
            )}
            {tab && (
              <Tabs
                value={tab.id}
                onValueChange={setChosen}
                className="mt-2 min-h-0 flex-1 gap-0"
              >
                <TabsList className="max-w-full justify-start gap-1 overflow-x-auto bg-transparent p-0 group-data-horizontal/tabs:h-8">
                  {tabs.map((one) => (
                    <TabsTrigger
                      key={one.id}
                      value={one.id}
                      className="h-8 flex-none rounded-lg border-0 px-3 text-sm font-normal data-active:bg-muted data-active:font-medium data-active:shadow-none! dark:data-active:border-transparent dark:data-active:bg-muted"
                    >
                      {one.label}
                    </TabsTrigger>
                  ))}
                </TabsList>
                <TabsContent
                  value={tab.id}
                  className="mt-2 min-h-0 flex-1 overflow-y-auto"
                >
                  <List
                    label={tab.label}
                    picks={tab.picks.filter((pick) =>
                      [pick.name, pick.summary].some((text) =>
                        text.toLowerCase().includes(words),
                      ),
                    )}
                    none={
                      tab.unread
                        ? "library.unread"
                        : words
                          ? "library.noMatch"
                          : "library.none"
                    }
                    open={open}
                  />
                </TabsContent>
              </Tabs>
            )}
          </>
        )}
        <div className="mt-4 flex items-center justify-between gap-2">
          {write && !shown ? (
            <SettingsButton
              className="h-9 rounded-row px-4 max-md:h-12 max-md:flex-1"
              onClick={write}
            >
              {t("skills.pick.write")}
            </SettingsButton>
          ) : (
            <span />
          )}
          <Button
            className="h-9 rounded-row px-4 font-[550] max-md:h-12 max-md:flex-1"
            onClick={close}
          >
            {t("skills.pick.done")}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

function List({
  label,
  picks,
  none,
  open,
}: {
  label: string;
  picks: Pick[];
  none: "library.none" | "library.noMatch" | "library.unread";
  open: (pick: Pick) => void;
}) {
  const { t } = useEnv();
  if (!picks.length) return <SettingsEmpty>{t(none)}</SettingsEmpty>;
  return (
    <ul
      aria-label={label}
      className="border-t **:data-name:text-name *:border-b [&_[data-slot=settings-row]]:px-0"
    >
      {picks.map((pick) => (
        <SkillRow
          key={pick.key}
          name={pick.name}
          summary={pick.summary}
          tag={
            pick.public ? (
              <SkillTag icon="public">{t("skills.tag.public")}</SkillTag>
            ) : (
              pick.org && <SkillTag icon="org">{pick.org}</SkillTag>
            )
          }
        >
          {pick.added ? (
            <span className="flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground">
              <CheckIcon aria-hidden className="size-3.5" />
              {t("library.added")}
            </span>
          ) : (
            pick.show && (
              <Button
                variant="outline"
                aria-label={`${t("library.add")} ${pick.name}`}
                onClick={() => open(pick)}
                className="h-9 shrink-0 rounded-row px-4 font-[550]"
              >
                {t("library.add")}
              </Button>
            )
          )}
        </SkillRow>
      ))}
    </ul>
  );
}
