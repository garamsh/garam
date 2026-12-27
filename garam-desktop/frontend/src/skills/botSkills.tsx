import { SkillsProvider, useRead } from "@garam/design/skills/env";
import {
  type BotSkill,
  type BotSkills,
  type BotSkillsPort,
  BotSkillsTab,
} from "@garam/design/skills/bot-skills";
import type { BotTab } from "@garam/design/bots/profile";
import { ChevronRightIcon } from "lucide-react";
import { useCallback, useMemo } from "react";

import { useHeld } from "@garam/design/hooks/use-held";
import { botPageTab } from "../bots/BotProfile";
import { useLanguage, useT } from "../i18n";
import { libraryPort, orgSkillOf, orgSkills } from "./libraryPort";
import type { Bot } from "../core/place";
import { type Registration, RegistrationState } from "../core/registeredBots";
import type { SkillCalls } from "../core/skillAdmin";
import type { LibraryCalls } from "../core/skillLibrary";
import { useSkillsEnv } from "./skillsPort";
import { answeredInTime } from "../core/tasks";

// What the screens of a bot's skills ask the app for.
export interface BotSkillsSource {
  library: LibraryCalls;
  // Absent where the app reads no organization's.
  skills?: SkillCalls;
  account?: string;
}

// Where an organization knows the bot, which is then given that
// organization's skills and none of its owner's.
interface Placed {
  org: string;
  grn: string;
  // The seat it fills, whose owner accepts each version.
  seat?: string;
}

function placed(bot: Bot, registrations: Registration[]): Placed | undefined {
  const registered = registrations.find(
    (one) =>
      one.bot === bot.name && one.state === RegistrationState.StateActive,
  );
  if (registered)
    return {
      org: registered.organization,
      grn: `grn:${registered.organization}/iam/bot/${registered.slug}`,
      seat: registered.seat || undefined,
    };
  if (!bot.garam) return undefined;
  const { org, id } = bot.garam;
  return { org, grn: `grn:${org}/iam/bot/${id}` };
}

// The person's own skills of one of their bots.
async function ownSkills(calls: LibraryCalls, bot: string): Promise<BotSkills> {
  const kept = await answeredInTime(calls.skills());
  const shown = (one: (typeof kept)[number], on: boolean): BotSkill => ({
    id: one.id,
    name: one.name,
    summary: one.summary,
    public: (one.kind as string) === "public",
    unchecked: (one.kind as string) !== "own",
    on: on && !(one.off ?? []).includes(bot),
  });
  // One the organization no longer gives is not the bot's: the list of
  // the person's skills says so and takes it out.
  const turnedOn = (await orgSkills(calls)).filter(
    (one) =>
      one.state !== "gone" && (one.bots === "all" || one.bots.includes(bot)),
  );
  const orgs = [...new Set(turnedOn.map((one) => one.origin.org!))];
  return {
    referred: orgs.map((name) => ({
      name,
      skills: turnedOn
        .filter((one) => one.origin.org === name)
        .map((one) => ({
          id: one.id,
          name: one.name,
          summary: one.summary,
          unread: !!one.state,
          denied: one.state === "denied",
        })),
    })),
    own: kept
      .filter((one) => !one.allBots && (one.bots ?? []).includes(bot))
      .map((one) => shown(one, true)),
    every: kept
      .filter((one) => one.allBots)
      .map((one) => shown(one, !one.allOff)),
    teams: [],
  };
}

// What the organization gave the bot: what is on and applied to all of
// it or to a team the bot is in, and for a seat's bot what its owner
// accepted (ADR-0429 decision 7).
async function givenSkills(
  from: Required<BotSkillsSource>,
  at: Placed,
): Promise<BotSkills> {
  const { library, skills, account } = from;
  const [list, teams, organizations, waiting] = await Promise.all([
    answeredInTime(skills.list(account, at.org)),
    answeredInTime(library.teams(at.org)),
    answeredInTime(library.organizations()),
    at.seat
      ? answeredInTime(skills.waiting(account, at.org, at.seat))
      : Promise.resolve([]),
  ]);
  const never = new Set(
    (waiting ?? []).filter((one) => !one.accepted).map((one) => one.skill),
  );
  const applied = (list.items ?? []).filter(
    (one) => one.on && one.version && !never.has(one.id),
  );
  const mine = (
    await Promise.all(
      teams.map(async (team) =>
        (await answeredInTime(library.teamMembers(at.org, team.id))).includes(
          at.grn,
        )
          ? [team]
          : [],
      ),
    )
  ).flat();
  const shown = (one: (typeof applied)[number]): BotSkill => ({
    id: one.id,
    name: one.name,
    summary: one.summary,
  });
  const whole = applied.filter((one) => one.target?.all);
  // A skill of several of the bot's teams is listed under the first.
  const listed = new Set(whole.map((one) => one.id));
  return {
    own: [],
    every: [],
    teams: mine.map((team) => ({
      name: team.name,
      skills: applied
        .filter((one) => {
          if (listed.has(one.id) || !one.target?.teams?.includes(team.grn))
            return false;
          listed.add(one.id);
          return true;
        })
        .map(shown),
    })),
    organization: {
      name:
        organizations.find((one) => one.id === at.org)?.name ?? String(at.org),
      skills: whole.map(shown),
    },
  };
}

// A skill that was listed and is gone by the time it is opened.
function found<T>(one: T | undefined): T {
  if (one === undefined)
    throw new Error("gone", { cause: { code: "skill.notListed" } });
  return one;
}

export function botSkillsPort(
  from: BotSkillsSource,
  bot: Bot,
  own: boolean,
  registrations: () => Promise<Registration[]>,
): BotSkillsPort {
  const { library, skills, account } = from;
  const given = async (): Promise<BotSkills> => {
    if (own) return ownSkills(library, bot.name);
    const at = placed(bot, await answeredInTime(registrations()));
    if (!at || !skills || !account) return { own: [], every: [], teams: [] };
    return givenSkills({ library, skills, account }, at);
  };
  return {
    // Every bot has garam's own beside what it is given.
    skills: async () => {
      const [read, garam] = await Promise.all([
        given(),
        answeredInTime(library.garamSkill()),
      ]);
      return { ...read, garam };
    },
    read: async (id) => {
      if (own) {
        if (orgSkillOf(id)) {
          const turnedOn = await orgSkills(library);
          return found(turnedOn.find((one) => one.id === id)?.body);
        }
        const kept = await answeredInTime(library.skills());
        return found(kept.find((one) => one.id === id)?.body);
      }
      const at = placed(bot, await answeredInTime(registrations()));
      if (!at || !skills || !account) return found<string>(undefined);
      const waiting = at.seat
        ? await answeredInTime(skills.waiting(account, at.org, at.seat))
        : [];
      // A seat's bot has the version its owner accepted.
      const accepted = (waiting ?? []).find(
        (one) => one.skill === id,
      )?.accepted;
      if (accepted) return found(accepted.body);
      const list = await answeredInTime(skills.list(account, at.org));
      const { version } = found(
        (list.items ?? []).find((one) => one.id === id),
      );
      const shown = await answeredInTime(
        skills.version(account, at.org, id, version!),
      );
      return found(shown.body);
    },
    change: async (id, on) => {
      const kept = (await answeredInTime(library.skills())).find(
        (one) => one.id === id,
      );
      if (!kept?.allBots) return library.switch(id, bot.name, on);
      // One given to all bots is turned off for all of them, and turning
      // it on also undoes what turned it off for this one.
      await library.switchAll(id, on);
      if (on && (kept.off ?? []).includes(bot.name))
        await library.switch(id, bot.name, true);
    },
  };
}

const count = (of: BotSkills) =>
  of.own.length +
  of.every.length +
  of.teams.reduce((sum, team) => sum + team.skills.length, 0) +
  (of.organization?.skills.length ?? 0) +
  (of.referred ?? []).reduce((sum, org) => sum + org.skills.length, 0);

// Whether the bot is the person's own, which alone is given their
// skills; unread until the core answered.
function useOwn(library: LibraryCalls, bot: string) {
  return useRead(
    useCallback(
      async () => (await answeredInTime(library.ownBots([bot]))).includes(bot),
      [library, bot],
    ),
  ).data;
}

function usePort(
  from: BotSkillsSource,
  bot: Bot,
  own: boolean | undefined,
  registrations: () => Promise<Registration[]>,
) {
  const { library, skills, account } = from;
  // A poll of the bots hands a new object each time; what the port
  // reads of it is these.
  const { name, garam } = bot;
  return useMemo(
    () =>
      botSkillsPort({ library, skills, account }, bot, !!own, registrations),
    [library, skills, account, name, garam?.org, garam?.id, own, registrations],
  );
}

// The Skills tab of a bot's own page.
export function SkillsOfBot({
  from,
  bot,
  called,
  about,
  registrations,
  counted,
}: {
  from: BotSkillsSource;
  bot: Bot;
  // The name the person gave it.
  called: string;
  about: string;
  registrations: () => Promise<Registration[]>;
  counted: (count: number) => void;
}) {
  const env = useSkillsEnv();
  const { spoken } = useLanguage();
  const own = useOwn(from.library, bot.name);
  const port = usePort(from, bot, own, registrations);
  const library = useMemo(
    () => libraryPort(from.library, spoken, from.account, from.skills),
    [from.library, from.skills, from.account, spoken],
  );
  if (own === undefined) return null;
  return (
    <SkillsProvider env={env}>
      <BotSkillsTab
        port={port}
        bot={{ id: bot.name, name: called, about }}
        library={library}
        seat={!own}
        counted={counted}
      />
    </SkillsProvider>
  );
}

// The line a bot's panel beside its chat says of its skills, which
// leads to the tab of its own page.
export function SkillsLine({
  from,
  bot,
  registrations,
  open,
}: {
  from: BotSkillsSource;
  bot: Bot;
  registrations: () => Promise<Registration[]>;
  open: () => void;
}) {
  const t = useT();
  const [, setTab] = useHeld<BotTab>(botPageTab(bot.name), "doing");
  const own = useOwn(from.library, bot.name);
  const port = usePort(from, bot, own, registrations);
  const read = useRead(
    useCallback(
      async () => (own === undefined ? undefined : count(await port.skills())),
      [port, own],
    ),
  );
  return (
    <button
      type="button"
      onClick={() => {
        setTab("skills");
        open();
      }}
      className="flex w-full items-center justify-between border-b px-4 py-3 text-left text-sm font-semibold hover:bg-muted/50"
    >
      <span>
        {t("botProfile.skills")}
        {read.data !== undefined && ` ${read.data}`}
      </span>
      <ChevronRightIcon aria-hidden className="size-4 text-muted-foreground" />
    </button>
  );
}
