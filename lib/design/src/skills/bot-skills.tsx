import { PackageIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

import { Rows } from "../components/rows-loading";
import {
  SettingsButton,
  SettingsFailure,
  SettingsList,
  SettingsRow,
  SettingsTile,
} from "../settings/frame";
import { Button } from "../ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "../ui/dialog";
import { Bare } from "./bare";
import { useEnv, useRead } from "./env";
import { fit } from "./fit";
import { STATES } from "./in-use";
import {
  raises,
  type LibraryBot,
  type LibraryPort,
  type OrgLibrarySkill,
  type OwnSkill,
  type PublicSkill,
  type SkillPreview,
} from "./library-port";
import { type Pick, PickDialog, type PickTab, type Shown } from "./pick-dialog";
import { SkillRow, SkillSection, SkillTag } from "./rows";
import { WriteDialog } from "./write-dialog";

// How long the public list is good for.
const DAY = 24 * 60 * 60 * 1000;
// How many skills are recommended.
const SUITED = 5;

export interface BotSkill {
  id: string;
  name: string;
  summary: string;
  // From the public list.
  public?: boolean;
  // Read for the person's own, whether for this bot alone or for all of
  // their bots; a received skill is not turned off here.
  on?: boolean;
  // Text garam has not checked, which its text is said with.
  unchecked?: boolean;
  // Its words could not be read just now, and it has none.
  unread?: boolean;
  // Unread because the person may not read it.
  denied?: boolean;
}

// What a bot is given, by where it is from.
export interface BotSkills {
  own: BotSkill[];
  // Given to all of the person's bots.
  every: BotSkill[];
  teams: { name: string; skills: BotSkill[] }[];
  organization?: { name: string; skills: BotSkill[] };
  // Organizations' skills the person turned on for their own bot.
  referred?: { name: string; skills: BotSkill[] }[];
  // The names of those in the bot's declaration.
  declared?: string[];
  // The text of garam's own.
  garam?: string;
}

export interface BotSkillsPort {
  skills: () => Promise<BotSkills>;
  // Turns one of the person's own off or on. One given to all of their
  // bots is turned off for all of them.
  change: (id: string, on: boolean) => Promise<unknown>;
  // The text the bot is given of a skill, where the app can show it.
  read?: (id: string) => Promise<string>;
}

// The bot the tab is of. Its role and introduction are what the
// recommended skills are chosen from.
export type SkilledBot = Omit<LibraryBot, "look">;

// A bot's "Skills" tab.
export function BotSkillsTab({
  port,
  bot,
  library,
  seat,
  show,
  counted,
}: {
  // The same object across draws.
  port: BotSkillsPort;
  bot: SkilledBot;
  // What skills are added from; absent where none can be.
  library?: LibraryPort;
  // A bot in an organization's seat is given that organization's alone.
  seat?: boolean;
  show?: (skill: BotSkill) => void;
  // How many the tab lists, once read.
  counted?: (count: number) => void;
}) {
  const { t, why } = useEnv();
  const read = useRead(useCallback(() => port.skills(), [port]));
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<string>();
  const [adding, setAdding] = useState(false);
  const [text, setText] = useState(false);
  const [opened, setOpened] = useState<{ skill: BotSkill; body: string }>();
  const data = read.data;
  const own = seat ? [] : (data?.own ?? []);
  const every = seat ? [] : (data?.every ?? []);
  const declared = seat ? [] : (data?.declared ?? []);
  const groups = [
    ...(data?.teams ?? []).map((team) => ({
      title: t("skills.from.team", { name: team.name }),
      skills: team.skills,
    })),
    ...(data?.organization
      ? [
          {
            title: t("skills.from.org", { name: data.organization.name }),
            skills: data.organization.skills,
          },
        ]
      : []),
    ...(data?.referred ?? []).map((org) => ({
      title: t("skills.from.org", { name: org.name }),
      skills: org.skills,
    })),
  ];
  const count = data
    ? own.length +
      every.length +
      declared.length +
      groups.reduce((sum, group) => sum + group.skills.length, 0)
    : undefined;
  useEffect(() => {
    if (count !== undefined) counted?.(count);
  }, [count, counted]);

  const flip = (skill: BotSkill, on: boolean) => {
    setBusy(true);
    setFailed(undefined);
    port
      .change(skill.id, on)
      .then(
        () => undefined,
        (error: unknown) =>
          setFailed(t("skills.failed", { reason: why(error) })),
      )
      .then(() => {
        setBusy(false);
        read.reload();
      });
  };
  const open = (skill: BotSkill) => {
    setFailed(undefined);
    port.read!(skill.id).then(
      (body) => setOpened({ skill, body }),
      (error: unknown) => setFailed(t("skills.failed", { reason: why(error) })),
    );
  };
  const row = (skill: BotSkill, switched?: boolean) => (
    <SkillRow
      key={skill.id}
      name={skill.unread ? t("library.org.skill") : skill.name}
      summary={
        skill.unread
          ? t(skill.denied ? STATES.denied : STATES.unread)
          : skill.summary
      }
      tag={
        skill.public && (
          <SkillTag icon="public">{t("skills.tag.public")}</SkillTag>
        )
      }
      show={
        skill.unread
          ? undefined
          : show
            ? () => show(skill)
            : port.read
              ? () => open(skill)
              : undefined
      }
      toggle={
        switched
          ? { on: !!skill.on, busy, run: (on) => flip(skill, on) }
          : undefined
      }
    />
  );
  const addable = !seat && !!library;

  return (
    // The drawn space under the tabs, which the narrow screen's gap
    // between them and a tab's content falls short of.
    <div className="max-md:pt-5">
      {failed && (
        <div className="mb-3">
          <SettingsFailure>{failed}</SettingsFailure>
        </div>
      )}
      {read.failure !== undefined && (
        <div className="mb-3 flex flex-wrap items-center gap-2">
          <SettingsFailure>
            {t("skills.failed", { reason: why(read.failure) })}
          </SettingsFailure>
          <SettingsButton onClick={read.reload}>
            {t("skills.retry")}
          </SettingsButton>
        </div>
      )}
      {!data && read.failure === undefined && (
        <Rows label={t("skills.reading")} avatar={false} />
      )}
      {count === 0 && !addable && !data?.garam && (
        <p className="text-sm text-muted-foreground">{t("skills.none")}</p>
      )}
      {data && (
        <>
          {(own.length > 0 || declared.length > 0 || addable) && (
            <SkillSection
              title={t("skills.bot.only", { name: bot.name })}
              action={
                addable && (
                  <Button
                    className="h-8 rounded-row px-3 font-[550]"
                    onClick={() => setAdding(true)}
                  >
                    {t("skills.add")}
                  </Button>
                )
              }
            >
              {[
                ...own.map((skill) => row(skill, true)),
                ...declared.map((name) => (
                  <SkillRow
                    key={`declared ${name}`}
                    name={name}
                    tag={
                      <SkillTag icon="file">
                        {t("skills.tag.declared")}
                      </SkillTag>
                    }
                  />
                )),
              ]}
            </SkillSection>
          )}
          {every.length > 0 && (
            <SkillSection title={t("skills.bot.every")}>
              {every.map((skill) => row(skill, true))}
            </SkillSection>
          )}
          {groups.map(
            (group) =>
              group.skills.length > 0 && (
                <SkillSection key={group.title} title={group.title}>
                  {group.skills.map((skill) => row(skill))}
                </SkillSection>
              ),
          )}
          {data.garam && (
            <div className="mt-8 max-md:mt-5">
              <SettingsList label={t("skills.bot.garam")}>
                <li>
                  <SettingsRow
                    leading={
                      <SettingsTile>
                        <PackageIcon />
                      </SettingsTile>
                    }
                    title={
                      <button
                        type="button"
                        onClick={() => setText(true)}
                        className="text-left outline-none after:absolute after:inset-0 focus-visible:after:ring-2 focus-visible:after:ring-ring focus-visible:after:ring-inset"
                      >
                        {t("skills.bot.garam")}
                      </button>
                    }
                  />
                </li>
              </SettingsList>
            </div>
          )}
        </>
      )}
      {text && data?.garam && (
        <Dialog open onOpenChange={(open) => !open && setText(false)}>
          <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto p-6 sm:max-w-2xl">
            <DialogTitle className="pr-8 text-lg font-[650]">
              {t("skills.bot.garam")}
            </DialogTitle>
            <DialogDescription className="sr-only">
              {t("skills.bot.garam")}
            </DialogDescription>
            <Bare read label={t("library.body")} after={data.garam} />
          </DialogContent>
        </Dialog>
      )}
      {opened && (
        <Dialog open onOpenChange={(open) => !open && setOpened(undefined)}>
          <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto p-6 sm:max-w-2xl">
            <DialogTitle className="pr-8 text-lg font-[650]">
              {opened.skill.name}
            </DialogTitle>
            <DialogDescription className="text-sm break-words text-muted-foreground">
              {opened.skill.summary}
            </DialogDescription>
            {opened.skill.unchecked && (
              <p className="text-sm font-medium">{t("library.unchecked")}</p>
            )}
            <Bare read label={t("library.body")} after={opened.body} />
          </DialogContent>
        </Dialog>
      )}
      {adding && library && (
        <BotPick
          library={library}
          bot={bot}
          close={() => setAdding(false)}
          added={read.reload}
        />
      )}
    </div>
  );
}

// The window a skill of this one bot is picked from.
function BotPick({
  library,
  bot,
  added,
  close,
}: {
  library: LibraryPort;
  bot: SkilledBot;
  added: () => void;
  close: () => void;
}) {
  const { t, why, when } = useEnv();
  const list = useRead(
    useCallback(async () => {
      const read = await library.browse();
      const old =
        !!read.publicAsOf && Date.now() - Date.parse(read.publicAsOf) > DAY;
      return { ...read, old };
    }, [library]),
  );
  const mine = useRead(useCallback(async () => library.mine?.(), [library]));
  const [writing, setWriting] = useState(false);
  const reload = () => {
    list.reload();
    mine.reload();
  };
  const done = () => {
    reload();
    added();
  };

  const given = (skill: OwnSkill) =>
    skill.bots === "all" || skill.bots.includes(bot.id);
  // One the person keeps is given to this bot too, not added twice.
  const give = (skill: OwnSkill) =>
    library.retarget!(skill.id, [
      ...(skill.bots === "all" ? [] : skill.bots),
      bot.id,
    ]);
  const kept = (sha256: string) =>
    mine.data?.find(
      (one) => one.origin.kind !== "org" && one.sha256 === sha256,
    );

  const publicPick = (skill: PublicSkill): Pick => {
    const has = kept(skill.sha256);
    return {
      key: skill.id,
      name: skill.name,
      summary: skill.summary,
      public: true,
      added: !!has && given(has),
      show: async () => ({
        name: skill.name,
        summary: skill.summary,
        body: skill.body,
        origin: { kind: "public", ...skill },
        left: skill.left,
        unchecked: true,
        blocked: list.data?.old
          ? [
              t("library.old"),
              list.data.publicAsOf && when(list.data.publicAsOf),
            ]
              .filter(Boolean)
              .join(" ")
          : undefined,
        add: () =>
          has && library.retarget
            ? give(has)
            : library.add({
                source: {
                  kind: "public",
                  id: skill.id,
                  version: skill.version,
                },
                sha256: skill.sha256,
                to: { bots: [bot.id] },
              }),
      }),
    };
  };
  const fromPreview = (preview: SkillPreview, accepted?: number): Shown => ({
    note: raises(preview, accepted) ? t("library.raises") : undefined,
    name: preview.name,
    summary: preview.summary,
    body: preview.body,
    origin: preview.origin,
    left: preview.left,
    add: () =>
      library.add({
        source: preview.ref,
        sha256: preview.sha256,
        to: { bots: [bot.id] },
      }),
  });
  const orgPick = (skill: OrgLibrarySkill): Pick => ({
    key: `${skill.org} ${skill.id}`,
    name: skill.name,
    summary: skill.summary,
    org: skill.orgName,
    added:
      skill.added &&
      (!skill.bots || skill.bots === "all" || skill.bots.includes(bot.id)),
    show:
      library.preview &&
      (async () => {
        const preview = await library.preview!({
          kind: "org",
          org: skill.org,
          skill: skill.id,
        });
        return preview && !("choose" in preview)
          ? fromPreview(preview, skill.accepted)
          : undefined;
      }),
  });
  const ownPick = (skill: OwnSkill): Pick => ({
    key: skill.id,
    name: skill.name,
    summary: skill.summary,
    added: given(skill),
    show:
      library.retarget &&
      (async () => ({
        name: skill.name,
        summary: skill.summary,
        body: skill.body,
        origin: skill.origin,
        unchecked: !["own", "org"].includes(skill.origin.kind),
        add: () => give(skill),
      })),
  });

  const tabs: PickTab[] = [];
  const read = list.data;
  if (read) {
    const picks = [
      ...read.organization.map((skill) => ({ skill, pick: orgPick(skill) })),
      ...read.public.map((skill) => ({ skill, pick: publicPick(skill) })),
    ];
    const suited = fit(
      [bot],
      picks.map(({ skill, pick }) => ({
        name: skill.name,
        summary: skill.summary,
        pick,
      })),
      SUITED,
    ).map(({ skill }) => skill.pick);
    if (suited.length)
      tabs.push({
        id: "suits",
        label: t("skills.pick.suits"),
        picks: suited,
      });
    if (mine.data)
      tabs.push({
        id: "mine",
        label: t("skills.pick.mine"),
        picks: mine.data
          .filter((skill) => skill.origin.kind !== "public" && !skill.state)
          .map(ownPick),
      });
    for (const org of new Set(read.organization.map((skill) => skill.org))) {
      const theirs = read.organization.filter((skill) => skill.org === org);
      tabs.push({
        id: org,
        label: theirs[0].orgName,
        picks: theirs.map(orgPick),
      });
    }
    tabs.push({
      id: "public",
      label: t("skills.pick.public"),
      picks: read.public.map(publicPick),
      unread: !read.publicAsOf && !read.publicUnreadable,
    });
  }

  if (writing && library.save)
    return (
      <WriteDialog
        save={library.save}
        close={(wrote) => {
          setWriting(false);
          if (wrote) reload();
        }}
        late={reload}
      />
    );
  const failure = list.failure ?? mine.failure;
  return (
    <PickDialog
      title={t("skills.add.to", { name: bot.name })}
      tabs={tabs}
      loading={!read && list.failure === undefined}
      failure={
        failure === undefined
          ? undefined
          : t("skills.failed", { reason: why(failure) })
      }
      write={library.save ? () => setWriting(true) : undefined}
      added={done}
      close={close}
    />
  );
}
