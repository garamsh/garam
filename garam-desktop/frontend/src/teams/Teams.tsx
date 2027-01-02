import { useTeamSeats } from "@garam/design/seats/team-seats";
import { type GiveTaskProps, TeamsProvider } from "@garam/design/teams/env";
import type { Team, TeamsPort } from "@garam/design/teams/port";
import { SkillsProvider, useRead } from "@garam/design/skills/env";
import { TeamSkillsTab } from "@garam/design/skills/team-skills";
import { TeamsScreen, type TeamsPart } from "@garam/design/teams/teams";
import { BotIcon } from "lucide-react";
import {
  type ComponentType,
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useMemo,
  useRef,
  useState,
} from "react";

import { LooksContext } from "../components/HubAvatar";
import { useLanguage, useT } from "../i18n";
import { libraryPort } from "../skills/libraryPort";
import { whyAway } from "../bots/placedState";
import { message } from "../lib/message";
import type { Core } from "../core/place";
import { useBotsHere } from "../lib/platform";
import { seatsPort, useSeatsEnv } from "./seatsPort";
import { skillsPort, useSkills, useSkillsEnv } from "../skills/skillsPort";
import { answeredInTime } from "../core/tasks";
import { workTaskCalls } from "../core/workTasks";
import { NewTaskHere } from "../tasks/NewTaskHere";
import { inHand } from "../lib/inHand";

export type { TeamsPart };

// Every seat of the organization's, for the list of its bots that the
// Teams screen shows, the menu that adds one, and the way to read them
// again after a step taken in that list.
const SeatList = createContext<{
  list?: ReactNode;
  more?: ReactNode;
  reread?: () => void;
}>({});
export const useSeatList = () => useContext(SeatList);

const TEAM_ACTS = [
  ["rename", "iam:group.update"],
  ["move", "iam:group.update"],
  ["add", "iam:group.member-add"],
  ["remove", "iam:group.member-remove"],
  ["delete", "iam:group.delete"],
] as const;
const CHECKS = 50;

// The desktop's answers to the Teams screen, each read given its time.
function teamsPort(core: Core, t: ReturnType<typeof useT>): TeamsPort {
  const tasks = core.tasks;
  return {
    teams: (org) => answeredInTime(core.teams(org)),
    teamMembers: (org, team) => answeredInTime(core.teamMembers(org, team)),
    members: async (org) =>
      (await answeredInTime(core.members(org))) ?? undefined,
    teamBots: (org) => answeredInTime(core.teamBots(org)),
    presence: async (org) =>
      (await answeredInTime(core.presence(org))).map((one) => ({
        ...one,
        label: whyAway(t, one),
      })),
    abouts: async (org, ids) =>
      new Map(
        Object.entries(await answeredInTime(core.abouts(org, ids))).flatMap(
          ([id, line]) => (line ? [[id, line] as const] : []),
        ),
      ),
    // The viewer's list holds the tasks that name them, so this says
    // what a person is on of those alone.
    doing:
      tasks &&
      (async (org) => {
        const list = await answeredInTime(workTaskCalls.list(false));
        return inHand(
          list.tasks ?? [],
          (task) => task.org === org,
          (title, count) =>
            t("frame.doingMore", { title, count: String(count) }),
        );
      }),
    denied: async (org, teams) => {
      const asked: [key: string, action: string, team?: string][] = [
        ["create", "iam:group.create"],
        ...teams.flatMap((team) =>
          TEAM_ACTS.map(([act, action]): [string, string, string] => [
            `${act}:${team}`,
            action,
            team,
          ]),
        ),
      ];
      const refused = new Set<string>();
      // The platform answers so many checks in one request.
      for (let at = 0; at < asked.length; at += CHECKS) {
        const part = asked.slice(at, at + CHECKS);
        const answers = await answeredInTime(
          core.checkPermissions(
            org,
            part.map(([, action, team]) => ({
              action,
              resourceType: team ? "group" : "",
              resource: team ?? "",
            })),
          ),
          // A part not answered leaves its changes to the platform, and
          // what the others refused stands.
        ).catch((error: unknown) => {
          console.error(error);
          return [];
        });
        answers.forEach((one, i) => {
          if (one.decision === "deny") refused.add(part[i][0]);
        });
      }
      return refused;
    },
    createTeam: (org, name, parent) => core.createTeam(org, name, parent),
    renameTeam: (org, team, name) => core.renameTeam(org, team, name),
    moveTeam: (org, team, parent) => core.moveTeam(org, team, parent),
    deleteTeam: (org, team) => core.deleteTeam(org, team),
    addTeamMember: (org, team, id) => core.addTeamMember(org, team, id),
    removeTeamMember: (org, team, id) => core.removeTeamMember(org, team, id),
    mailTeam: (org, team, body) => core.mailTeam(org, team, body),
  };
}

// The window a task of a team is written in, mounted from the first
// press so that what was written is kept.
function giveTaskFrom(
  core: Core,
  org: string,
  orgName: string,
): ComponentType<GiveTaskProps> {
  return function Give({ candidates, on, close, given }) {
    const [begun, setBegun] = useState(false);
    if (on && !begun) setBegun(true);
    return (
      begun && (
        <NewTaskHere
          core={core}
          org={org}
          orgName={orgName}
          open={!!on}
          prefer={candidates}
          close={close}
          made={given}
        />
      )
    );
  };
}

// A team's "Skills" tab, where the organization answers its skills.
// What the public list adds is offered where the server takes it.
function useTeamSkills(
  core: Core,
  org: string,
  orgName: string,
  account: string | undefined,
  openSkill: ((page: string) => void) | undefined,
) {
  // The screen reads again where what it is given changes, which the
  // app's own function does on every draw.
  const opening = useRef(openSkill);
  opening.current = openSkill;
  const show = useCallback((page: string) => opening.current?.(page), []);
  const env = useSkillsEnv();
  const { spoken } = useLanguage();
  const { data } = useSkills(core.skills, account, org);
  const takes = useRead(
    useCallback(
      async () =>
        !!account &&
        !!core.library &&
        (await answeredInTime(core.library.takesPublic(account))),
      [core, account],
    ),
  ).data;
  const port = useMemo(
    () => core.skills && account && skillsPort(core.skills, account),
    [core, account],
  );
  const library = useMemo(
    () =>
      takes && core.library
        ? libraryPort(core.library, spoken, account, core.skills)
        : undefined,
    [takes, core, spoken, account],
  );
  const answers = !!data;
  return useMemo(
    () =>
      answers && port
        ? (team: Team, counted: (count: number) => void) => (
            <SkillsProvider env={env}>
              <TeamSkillsTab
                key={team.grn}
                port={port}
                org={org}
                orgName={orgName}
                team={{ id: team.grn, name: team.name }}
                library={library}
                show={show}
                counted={counted}
              />
            </SkillsProvider>
          )
        : undefined,
    [answers, port, env, org, orgName, library, show],
  );
}

// The organization's Teams screen (ADR-0398), the one the web draws too.
export function Teams({
  core,
  account,
  orgName = "",
  openSkill,
  ...screen
}: Omit<React.ComponentProps<typeof TeamsScreen>, "port"> & {
  core: Core;
  // Who is signed in, whose unsent words are kept by them.
  account?: string;
  orgName?: string;
  // Opens a skill's page in the organization's Cowork.
  openSkill?: (page: string) => void;
}) {
  const t = useT();
  const botsHere = useBotsHere();
  const skills = useTeamSkills(core, screen.org, orgName, account, openSkill);
  const looks = useContext(LooksContext);
  // The screen reads again where this changes, and env does with every
  // read of the seats.
  const why = useCallback((error: unknown) => message(error, t), [t]);
  const seatsEnv = useSeatsEnv();
  const seatPort = useMemo(() => seatsPort(core, account), [core, account]);
  const { seats, list, more, dialog, reread } = useTeamSeats(
    seatsEnv,
    seatPort,
    screen.org,
  );
  const giveTask = useMemo(
    () => (core.tasks ? giveTaskFrom(core, screen.org, orgName) : undefined),
    [core, screen.org, orgName],
  );
  const env = useMemo(
    () => ({
      seats,
      t,
      why,
      looks,
      // A bot of another PC is picked from its ID on that PC.
      seed: (bot: { id: string }) => bot.id.replace(/^far:[^:]+:/, ""),
      giveTask,
      skills,
    }),
    [seats, t, why, looks, giveTask, skills],
  );
  const port = useMemo(() => teamsPort(core, t), [core, t]);
  return (
    <TeamsProvider env={env}>
      <SeatList.Provider value={{ list, more, reread }}>
        <TeamsScreen
          port={port}
          {...screen}
          actions={
            botsHere
              ? [
                  {
                    label: t("orgBots.command"),
                    icon: BotIcon,
                    run: () => screen.show("bots"),
                  },
                ]
              : undefined
          }
        />
      </SeatList.Provider>
      {dialog}
    </TeamsProvider>
  );
}
