import {
  BotIcon,
  CheckIcon,
  GlobeIcon,
  SearchIcon,
  UsersIcon,
} from "lucide-react";
import { type ReactNode, useCallback, useId, useState } from "react";

import { Rows } from "../components/rows-loading";
import { ScreenHead } from "../components/screen-head";
import { cn } from "../lib/class-names";
import {
  SettingsButton,
  SettingsEmpty,
  SettingsFailure,
  SETTINGS_FIELD,
} from "../settings/frame";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../ui/tabs";
import { AddDialog } from "./add-dialog";
import { Bare } from "./bare";
import { SkillDialog } from "./dialog";
import { useEnv, useRead } from "./env";
import { fit } from "./fit";
import { GithubDialog } from "./github-dialog";
import { InUse, STATES, useUsedWords } from "./in-use";
import {
  CATEGORIES,
  type Category,
  type LibraryPort,
  type OrgLibrarySkill,
  type OwnSkill,
  type PublicSkill,
  type SkillPreview,
  raises,
  type SkillRef,
} from "./library-port";
import { NewMenu } from "./new-menu";
import { SkillShelf } from "./shelf";
import { SkillView } from "./skill-view";
import { WriteDialog } from "./write-dialog";

// How many skills a group shows before it is asked for all.
const SHOWN = 3;
// How long the public list is good for.
const DAY = 24 * 60 * 60 * 1000;

export interface LibraryAt {
  tab: "browse" | "mine";
  view?:
    | { of: "public"; id: string }
    | { of: "preview"; preview: SkillPreview }
    | { of: "own"; id: string };
}

type Open =
  | { of: "write"; own?: OwnSkill }
  | { of: "github" }
  | { of: "add"; source: SkillRef; sha256: string; unchecked: boolean }
  | { of: "retarget"; own: OwnSkill }
  | { of: "remove"; own: OwnSkill };

// One card of the list: the whole of it opens the skill, and so does
// its button, since a text is seen before it is added.
function Card({
  name,
  summary,
  from,
  icon,
  added,
  adds,
  open,
}: {
  name: string;
  summary: string;
  from: string;
  icon: ReactNode;
  added?: boolean;
  // Whether it can be added from here.
  adds: boolean;
  // Absent where the app cannot show this skill's text.
  open?: () => void;
}) {
  const { t } = useEnv();
  const title = useId();
  return (
    <li className="relative flex min-w-0 flex-col rounded-xl border bg-card pt-4 pr-4 pb-3 pl-4 has-[button]:hover:bg-muted">
      <h3 id={title} className="text-name leading-5.5 font-semibold">
        {open ? (
          <button
            type="button"
            onClick={open}
            className="block w-full truncate text-left outline-none after:absolute after:inset-0 after:rounded-xl focus-visible:after:ring-2 focus-visible:after:ring-ring"
          >
            {name}
          </button>
        ) : (
          <span className="block truncate">{name}</span>
        )}
      </h3>
      <p className="mt-1 line-clamp-2 text-sm md:h-10 leading-5 wrap-anywhere text-muted-foreground">
        {summary}
      </p>
      <div className="mt-3 flex min-h-8 items-center gap-2 text-xs text-muted-foreground [&>svg]:size-3.5 [&>svg]:shrink-0">
        {icon}
        <span className="min-w-0 flex-1 truncate">{from}</span>
        {added ? (
          <span className="flex items-center gap-1.5 pr-1">
            <CheckIcon aria-hidden className="size-3.5" />
            {t("library.added")}
          </span>
        ) : (
          adds &&
          open && (
            <Button
              variant="outline"
              aria-describedby={title}
              onClick={open}
              className="relative h-8 rounded-row px-3 text-xs font-[550] text-foreground max-md:h-9"
            >
              {t("library.add")}
            </Button>
          )
        )}
      </div>
    </li>
  );
}

function Group({
  title,
  all,
  children,
}: {
  title: string;
  // Set where the group is cut short until asked for.
  all?: boolean;
  children: ReactNode[];
}) {
  const { t } = useEnv();
  const [open, setOpen] = useState(false);
  const cut = !all && children.length > SHOWN;
  return (
    <section
      aria-label={title}
      className="mt-8 first-of-type:mt-10 max-md:first-of-type:mt-6"
    >
      <div className="mb-3 flex min-h-8 items-center justify-between gap-3 max-md:mb-2">
        <h2 className="min-w-0 truncate text-name font-semibold">{title}</h2>
        {cut && (
          <button
            type="button"
            aria-expanded={open}
            onClick={() => setOpen(!open)}
            className="shrink-0 text-sm text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
          >
            {t("library.more")}
          </button>
        )}
      </div>
      <ul className="grid gap-3 @3xl:grid-cols-2 @5xl:grid-cols-3">
        {cut && !open ? children.slice(0, SHOWN) : children}
      </ul>
    </section>
  );
}

// The skill library: what there is to add, and what the person's bots
// use. It stands in a column of its own and scrolls itself.
export function SkillLibrary({
  port,
  lead,
  at,
  go,
  download,
  head,
  openOrg,
}: {
  port: LibraryPort;
  // The app's menu button, on a narrow screen.
  lead?: ReactNode;
  // Where the person is, where the app keeps that.
  at?: LibraryAt;
  go?: (at: LibraryAt) => void;
  // Opens where the desktop app is had, from an app that keeps none of
  // the person's own skills.
  download?: () => void;
  // Where the app draws its own head, the skills are one screen under
  // it in place of the two tabs.
  head?: (action: ReactNode) => ReactNode;
  // Opens an organization's skill from that screen.
  openOrg?: (org: string, skill: string) => void;
}) {
  const env = useEnv();
  const { t, why, stale, when } = env;
  const [kept, setKept] = useState<LibraryAt>({ tab: "browse" });
  const here = at ?? kept;
  const [open, setOpen] = useState<Open>();
  const [moved, setMoved] = useState(false);
  const [failed, setFailed] = useState<string>();
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState<Category>();

  const move = (next: LibraryAt) => {
    setMoved(false);
    setFailed(undefined);
    if (go) go(next);
    else setKept(next);
  };
  const show = (view: LibraryAt["view"]) => move({ tab: here.tab, view });

  const list = useRead(
    useCallback(async () => {
      const read = await port.browse();
      const old =
        !!read.publicAsOf && Date.now() - Date.parse(read.publicAsOf) > DAY;
      return { ...read, old };
    }, [port]),
    undefined,
    { org: "", screen: "skill-library", id: "browse" },
  );
  const mine = useRead(
    useCallback(async () => port.mine?.(), [port]),
    undefined,
    { org: "", screen: "skill-library", id: "mine" },
  );
  const bots = useRead(useCallback(async () => port.bots?.(), [port]));
  const orgs = useRead(
    useCallback(async () => (await port.orgs?.()) ?? [], [port]),
    undefined,
    { org: "", screen: "skill-library", id: "orgs" },
  );
  const framed = !!head;
  const held = useRead(
    useCallback(
      async () => (framed ? await port.held?.() : undefined),
      [port, framed],
    ),
  );
  const used = useUsedWords(bots.data);

  const reload = () => {
    list.reload();
    mine.reload();
    held.reload();
  };
  const [rereading, setRereading] = useState(false);
  const reread = () => {
    setRereading(true);
    (port.reread?.() ?? Promise.resolve())
      // The line that no list was loaded stays and says it.
      .catch((error: unknown) => console.error(error))
      .then(() => {
        setRereading(false);
        list.reload();
      });
  };
  const failure = list.failure ?? mine.failure;
  const unread = bots.failure ?? orgs.failure;
  const said = (error: unknown) => t("skills.failed", { reason: why(error) });

  // A text read again, after it was found to have changed.
  const again = (preview: SkillPreview) => {
    const { ref } = preview;
    // A file is picked again by the person.
    if (ref.kind === "public" || ref.kind === "file") return;
    port.preview?.(ref).then(
      (next) =>
        next && !("choose" in next) && show({ of: "preview", preview: next }),
      (error: unknown) => setFailed(said(error)),
    );
  };
  const read = (source: Exclude<SkillRef, { kind: "public" }>) => {
    setFailed(undefined);
    port.preview?.(source).then(
      (next) =>
        next && !("choose" in next) && show({ of: "preview", preview: next }),
      (error: unknown) => setFailed(said(error)),
    );
  };

  const notices = (
    <div className="flex flex-col gap-2 empty:hidden">
      {moved && (
        <p role="status" className="mt-4 text-sm text-warn">
          {t("skills.apply.moved")}
        </p>
      )}
      {failed && <SettingsFailure>{failed}</SettingsFailure>}
    </div>
  );

  // The button that adds what a view shows.
  const adds = (
    source: SkillRef,
    sha256: string,
    unchecked: boolean,
    { added, old }: { added?: boolean; old?: boolean } = {},
  ) => {
    if (added)
      return (
        <span className="flex items-center gap-1.5 text-sm text-muted-foreground">
          <CheckIcon aria-hidden className="size-3.5" />
          {t("library.added")}
        </span>
      );
    const to = !!port.bots || (source.kind === "public" && !!orgs.data?.length);
    if (!to) {
      // An app that keeps none of the person's bots says where they are,
      // once it has answered that there is no organization either.
      return !port.bots && source.kind === "public" && orgs.data ? (
        <p className="text-sm text-muted-foreground">
          {t("library.mine.desktop")}
        </p>
      ) : null;
    }
    return (
      <Button
        disabled={old}
        onClick={() => {
          setMoved(false);
          setOpen({ of: "add", source, sha256, unchecked });
        }}
        className="h-9 rounded-row px-3 font-[550]"
      >
        {t("library.add")}
      </Button>
    );
  };

  const back = [
    { label: t("library.title"), go: () => move({ tab: "browse" }) },
    { label: t(`library.${here.tab}`), go: () => show(undefined) },
  ];

  const acceptedOf = (ref: SkillRef) =>
    ref.kind === "org"
      ? list.data?.organization.find(
          (one) => one.org === ref.org && one.id === ref.skill,
        )?.accepted
      : undefined;

  const viewed = () => {
    const view = here.view;
    if (!view) return null;
    if (view.of === "preview") {
      const { preview } = view;
      const unchecked =
        preview.origin.kind === "github" || preview.origin.kind === "file";
      return (
        <SkillView
          crumbs={back}
          name={preview.name}
          summary={preview.summary}
          body={preview.body}
          origin={preview.origin}
          left={preview.left}
          unchecked={unchecked}
          commitNamed={preview.commitNamed}
          action={adds(preview.ref, preview.sha256, unchecked)}
          notice={
            <>
              {raises(preview, acceptedOf(preview.ref)) && (
                <p className="mt-4 text-sm text-warn">{t("library.raises")}</p>
              )}
              {notices}
            </>
          }
        />
      );
    }
    if (view.of === "public") {
      const skill = list.data?.public.find((one) => one.id === view.id);
      if (!skill) return null;
      return (
        <SkillView
          crumbs={back}
          name={skill.name}
          summary={skill.summary}
          body={skill.body}
          origin={{ kind: "public", ...skill }}
          left={skill.left}
          unchecked
          action={adds(
            { kind: "public", id: skill.id, version: skill.version },
            skill.sha256,
            true,
            { added: skill.added, old: list.data?.old },
          )}
          notice={
            <>
              {notices}
              {list.data?.old && !skill.added && (
                <p className="mt-4 text-sm text-warn">
                  {t("library.old")}
                  {list.data.publicAsOf && (
                    <span className="ml-2 text-muted-foreground">
                      {when(list.data.publicAsOf)}
                    </span>
                  )}
                </p>
              )}
            </>
          }
        />
      );
    }
    const skill = mine.data?.find((one) => one.id === view.id);
    if (!skill) return null;
    const { newer, state } = skill;
    const whole = (of: { name: string; summary: string; body: string }) =>
      // The name and summary are read by the bot too.
      newer && (newer.name !== skill.name || newer.summary !== skill.summary)
        ? [of.name, of.summary, "", of.body].join("\n")
        : of.body;
    const { kind } = skill.origin;
    return (
      <SkillView
        crumbs={back}
        name={state ? t("library.org.skill") : skill.name}
        summary={state ? t(STATES[state]) : skill.summary}
        body={skill.body}
        origin={skill.origin}
        unchecked={kind === "public" || kind === "github" || kind === "file"}
        used={{
          words: used(skill.bots),
          change:
            !state && port.retarget && bots.data
              ? () => setOpen({ of: "retarget", own: skill })
              : undefined,
        }}
        action={
          kind === "own" &&
          port.save && (
            <SettingsButton
              onClick={() => setOpen({ of: "write", own: skill })}
            >
              {t("library.edit")}
            </SettingsButton>
          )
        }
        notice={notices}
        foot={
          port.remove && (
            <div className="mt-6 flex justify-end">
              <SettingsButton
                className="text-danger"
                onClick={() => setOpen({ of: "remove", own: skill })}
              >
                {t("library.remove")}
              </SettingsButton>
            </div>
          )
        }
      >
        {newer && (
          <div className="mt-8 flex flex-col items-start gap-3">
            <div className="w-full">
              <Bare
                read
                label={t("library.newer")}
                before={whole(skill)}
                after={whole(newer)}
              />
            </div>
            {port.takeVersion && (
              <SettingsButton
                onClick={() => {
                  setMoved(false);
                  setFailed(undefined);
                  port.takeVersion!({
                    id: skill.id,
                    sha256: newer.sha256,
                  }).then(reload, (error: unknown) => {
                    if (stale(error)) setMoved(true);
                    else setFailed(said(error));
                    reload();
                  });
                }}
              >
                {t("library.newer.use")}
              </SettingsButton>
            )}
          </div>
        )}
      </SkillView>
    );
  };

  const browse = () => {
    if (!list.data)
      return list.failure === undefined ? (
        <div className="mt-6">
          <Rows label={t("skills.reading")} avatar={false} />
        </div>
      ) : null;
    const words = search.trim().toLowerCase();
    const matches = (skill: {
      name: string;
      summary: string;
      categories?: Category[];
    }) =>
      !words ||
      [
        skill.name,
        skill.summary,
        ...(skill.categories ?? []).map((one) => t(`library.category.${one}`)),
      ].some((text) => text.toLowerCase().includes(words));
    const open = list.data.public.filter(
      (skill) =>
        matches(skill) && (!category || skill.categories.includes(category)),
    );
    // An organization's skills have no category.
    const theirs = category ? [] : list.data.organization.filter(matches);
    const suited =
      words || category
        ? []
        : fit(
            bots.data ?? [],
            list.data.public.filter((skill) => !skill.added),
          );
    const publicCard = (
      skill: PublicSkill,
      from = skill.author,
      Icon = GlobeIcon,
    ) => (
      <Card
        key={skill.id}
        name={skill.name}
        summary={skill.summary}
        from={from}
        icon={<Icon aria-hidden />}
        added={skill.added}
        adds={!!port.bots || !!orgs.data?.length}
        open={() => show({ of: "public", id: skill.id })}
      />
    );
    const orgCard = (skill: OrgLibrarySkill) => (
      <Card
        key={skill.id}
        name={skill.name}
        summary={skill.summary}
        from={skill.target}
        icon={<UsersIcon aria-hidden />}
        added={skill.added}
        adds={!!port.bots}
        open={
          port.preview &&
          (() => read({ kind: "org", org: skill.org, skill: skill.id }))
        }
      />
    );
    const byOrg = [...new Set(theirs.map((skill) => skill.org))].map((org) =>
      theirs.filter((skill) => skill.org === org),
    );
    const none = !list.data.public.length && !list.data.organization.length;
    // A list never read is not one that holds nothing.
    const unread =
      !list.data.publicAsOf &&
      !list.data.publicUnreadable &&
      !list.data.public.length;
    return (
      <>
        {list.data.publicUnreadable && (
          <p role="status" className="mt-6 text-sm text-warn">
            {t("library.unreadable")}
          </p>
        )}
        <div className="relative mt-6 max-md:mt-4">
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
              "h-11 rounded-row pl-9 text-name md:text-name",
            )}
          />
        </div>
        <div
          role="group"
          aria-label={t("library.categories")}
          className="mt-4 flex shrink-0 max-md:mt-3 flex-wrap gap-1.5 max-md:flex-nowrap max-md:overflow-x-auto"
        >
          {[undefined, ...CATEGORIES].map((one) => (
            <button
              key={one ?? "all"}
              type="button"
              aria-pressed={category === one}
              onClick={() => setCategory(one)}
              className={cn(
                "h-8 shrink-0 rounded-full border px-3 text-sm text-muted-foreground outline-none focus-visible:ring-3 focus-visible:ring-ring/50 max-md:h-10",
                category === one &&
                  "border-transparent bg-primary font-medium text-primary-foreground",
              )}
            >
              {t(`library.category.${one ?? "all"}`)}
            </button>
          ))}
        </div>
        {!!suited.length && (
          <Group title={t("library.suits")} all>
            {suited.map(({ skill, bot }) =>
              publicCard(
                skill,
                t("library.suits.bot", { name: bot.name }),
                BotIcon,
              ),
            )}
          </Group>
        )}
        {byOrg.map((skills) => (
          <Group
            key={skills[0].org}
            title={t("library.org", { org: skills[0].orgName })}
            all={!!words}
          >
            {skills.map(orgCard)}
          </Group>
        ))}
        {!!open.length && (
          <Group title={t("library.public")} all={!!words || !!category}>
            {open.map((skill) => publicCard(skill))}
          </Group>
        )}
        {unread && (
          <div className="mt-6 flex flex-wrap items-center gap-2">
            <p role="status" className="text-sm text-muted-foreground">
              {t("library.unread")}
            </p>
            <SettingsButton onClick={reread} disabled={rereading}>
              {t("library.reread")}
            </SettingsButton>
          </div>
        )}
        {!unread && !open.length && !theirs.length && (
          <div className="mt-6">
            <SettingsEmpty>
              {t(none ? "library.none" : "library.noMatch")}
            </SettingsEmpty>
          </div>
        )}
      </>
    );
  };

  const make = (
    <NewMenu
      write={port.save ? () => setOpen({ of: "write" }) : undefined}
      file={port.preview ? () => read({ kind: "file" }) : undefined}
      github={port.preview ? () => setOpen({ of: "github" }) : undefined}
    />
  );

  // Every skill on one screen. A public skill is given from its row,
  // and where the list is too old for that, its page says so.
  const shelf = () => (
    <>
      {notices}
      <SkillShelf
        mine={mine.data}
        bots={bots.data}
        orgs={held.data}
        open={list.data?.public}
        openOwn={(id) => show({ of: "own", id })}
        openOrg={(org, skill) => openOrg?.(org, skill)}
        openPublic={(id) => show({ of: "public", id })}
        give={(skill) => {
          if (list.data?.old) return show({ of: "public", id: skill.id });
          setMoved(false);
          setOpen({
            of: "add",
            source: {
              kind: "public",
              id: skill.id,
              version: skill.version,
            },
            sha256: skill.sha256,
            unchecked: true,
          });
        }}
      />
      {unread && (
        <div className="mt-6 flex flex-wrap items-center gap-2">
          <p role="status" className="text-sm text-muted-foreground">
            {t("library.unread")}
          </p>
          <SettingsButton onClick={reread} disabled={rereading}>
            {t("library.reread")}
          </SettingsButton>
        </div>
      )}
    </>
  );

  return (
    <>
      {!here.view && head?.(make)}
      <div
        className={cn(
          "@container flex min-h-0 min-w-0 flex-1 flex-col overflow-y-auto px-4 pb-16",
          framed && !here.view ? "md:px-6" : "md:px-10 md:pt-7",
        )}
      >
        {here.view ? (
          viewed()
        ) : framed ? null : (
          <>
            <ScreenHead title={t("library.title")} lead={lead}>
              {make}
            </ScreenHead>
            {notices}
          </>
        )}
        {failure !== undefined && (
          <div className="mt-4 flex flex-wrap items-center gap-2">
            <SettingsFailure>{said(failure)}</SettingsFailure>
            <SettingsButton onClick={reload}>
              {t("skills.retry")}
            </SettingsButton>
          </div>
        )}
        {!here.view && framed && shelf()}
        {!here.view && !framed && (
          <Tabs
            value={here.tab}
            onValueChange={(tab) => move({ tab: tab as LibraryAt["tab"] })}
            className="mt-5 gap-0 max-md:mt-3"
          >
            <TabsList
              variant="line"
              className="w-full justify-start gap-6 border-b p-0 group-data-horizontal/tabs:h-10 max-md:group-data-horizontal/tabs:h-12"
            >
              {(["browse", "mine"] as const).map((tab) => (
                <TabsTrigger
                  key={tab}
                  value={tab}
                  className="h-full flex-none rounded-none border-0 px-0 text-name font-normal data-active:font-semibold group-data-horizontal/tabs:after:-bottom-px max-md:text-base"
                >
                  {t(`library.${tab}`)}
                  {tab === "mine" && mine.data && " "}
                  {tab === "mine" && mine.data && (
                    <span className="tabular-nums">{mine.data.length}</span>
                  )}
                </TabsTrigger>
              ))}
            </TabsList>
            <TabsContent value="browse">{browse()}</TabsContent>
            <TabsContent value="mine" className="mt-4">
              {!port.mine ? (
                <div className="flex flex-col items-start gap-2 *:first:self-stretch">
                  <SettingsEmpty>{t("library.mine.desktop")}</SettingsEmpty>
                  {download && (
                    <SettingsButton onClick={download}>
                      {t("library.mine.download")}
                    </SettingsButton>
                  )}
                </div>
              ) : mine.data ? (
                <InUse
                  skills={mine.data}
                  bots={bots.data}
                  show={(id) => show({ of: "own", id })}
                />
              ) : (
                mine.failure === undefined && (
                  <Rows label={t("skills.reading")} avatar={false} />
                )
              )}
            </TabsContent>
          </Tabs>
        )}
        {open?.of === "write" && port.save && (
          <WriteDialog
            own={open.own}
            save={port.save}
            close={(done) => {
              setOpen(undefined);
              if (done) reload();
            }}
            late={reload}
          />
        )}
        {open?.of === "github" && port.preview && (
          <GithubDialog
            preview={port.preview}
            shown={(preview) => show({ of: "preview", preview })}
            close={() => setOpen(undefined)}
          />
        )}
        {open?.of === "add" && (
          <AddDialog
            bots={port.bots ? (bots.data ?? []) : undefined}
            orgs={open.source.kind === "public" ? (orgs.data ?? []) : []}
            action={t("library.add")}
            unchecked={open.unchecked}
            failure={unread === undefined ? undefined : said(unread)}
            run={(to) =>
              port.add({ source: open.source, sha256: open.sha256, to })
            }
            close={(done) => {
              setOpen(undefined);
              if (!done) return;
              reload();
              if (done === "added") return;
              setMoved(true);
              if (here.view?.of === "preview") again(here.view.preview);
            }}
            late={reload}
          />
        )}
        {open?.of === "retarget" && port.retarget && (
          <AddDialog
            bots={bots.data}
            orgs={[]}
            now={open.own.bots}
            action={t("library.save")}
            run={(to) =>
              port.retarget!(open.own.id, "bots" in to ? to.bots : [])
            }
            close={(done) => {
              setOpen(undefined);
              if (done) reload();
            }}
            late={reload}
          />
        )}
        {open?.of === "remove" && port.remove && (
          <SkillDialog
            narrow
            destroys
            title={t("library.remove.title", { name: open.own.name })}
            action={t("library.remove")}
            complete
            run={() => port.remove!(open.own.id)}
            close={(done) => {
              setOpen(undefined);
              if (!done) return;
              reload();
              show(undefined);
            }}
            late={reload}
          >
            <p className="text-sm text-muted-foreground">
              {t("library.remove.about")}
            </p>
          </SkillDialog>
        )}
      </div>
    </>
  );
}
