import { CoworkProvider } from "@garam/design/cowork/env/env";
import { useTeamSeats } from "@garam/design/seats/team-seats";
import { TeamsProvider } from "@garam/design/teams/env";
import { GiveTask, type GiveTaskProps } from "@garam/design/teams/give-task";
import type { TeamsPort } from "@garam/design/teams/port";
import { TeamsScreen, type TeamsPart } from "@garam/design/teams/teams";
import {
  type ComponentType,
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useMemo,
} from "react";

import { Stage } from "../bindings/github.com/garamsh/garam/lib/cowork";
import { LooksContext } from "./HubAvatar";
import { useT } from "./i18n";
import { whyAway } from "./placedState";
import { message } from "./message";
import type { Core } from "./place";
import { seatsPort, useSeatsEnv } from "./seatsPort";
import { answeredInTime } from "./tasks";
import { useTaskScreenEnv } from "./useTaskScreenEnv";

export type { TeamsPart };

// Every seat of the organization's, for the list of its bots that the
// Teams screen shows.
const SeatList = createContext<ReactNode>(null);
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
    // The inbox holds the tasks that name the viewer, so this says what
    // a person is on of those alone.
    doing:
      tasks &&
      (async (org) => {
        const doing = new Map<string, string>();
        const inbox = await answeredInTime(tasks.inbox());
        for (const task of inbox?.tasks ?? []) {
          if (task.org !== org || task.stage !== Stage.StageDoing) continue;
          if (!task.assignee.bot && !doing.has(task.assignee.id))
            doing.set(task.assignee.id, task.title);
        }
        return doing;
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

// The window a task is written in, inside the organization's Cowork.
function giveTaskFrom(
  core: Core,
  org: string,
  account: string | undefined,
): ComponentType<GiveTaskProps> {
  return function Give(props) {
    const env = useTaskScreenEnv({
      core,
      space: org,
      account,
      openLink: core.openLink,
    });
    return (
      <CoworkProvider env={env}>
        <GiveTask {...props} />
      </CoworkProvider>
    );
  };
}

// The organization's Teams screen (ADR-0398), the one the web draws too.
export function Teams({
  core,
  account,
  ...screen
}: Omit<React.ComponentProps<typeof TeamsScreen>, "port"> & {
  core: Core;
  // Who is signed in, whose unsent words are kept by them.
  account?: string;
}) {
  const t = useT();
  const looks = useContext(LooksContext);
  // The screen reads again where this changes, and env does with every
  // read of the seats.
  const why = useCallback((error: unknown) => message(error, t), [t]);
  const seatsEnv = useSeatsEnv();
  const seatPort = useMemo(() => seatsPort(core, account), [core, account]);
  const { seats, list, dialog } = useTeamSeats(seatsEnv, seatPort, screen.org);
  const env = useMemo(
    () => ({
      seats,
      t,
      why,
      looks,
      giveTask: core.tasks && giveTaskFrom(core, screen.org, account),
    }),
    [seats, t, why, looks, core, screen.org, account],
  );
  const port = useMemo(() => teamsPort(core, t), [core, t]);
  return (
    <TeamsProvider env={env}>
      <SeatList.Provider value={list}>
        <TeamsScreen port={port} {...screen} />
      </SeatList.Provider>
      {dialog}
    </TeamsProvider>
  );
}
