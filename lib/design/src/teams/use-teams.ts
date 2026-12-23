import { useCallback, useEffect, useMemo, useState } from "react";

import type { BotStatus } from "../components/status-mark";
import { useEnv } from "./env";
import type { Team, TeamAct, TeamsPort } from "./port";
import { readMembers, teamTree } from "./tree";

// Who a team may hold, as the screens draw them.
export interface Person {
  id: string;
  name: string;
  bot: boolean;
  // A person's role in the organization, none for a bot.
  role?: string;
  you?: boolean;
  // Who registered a bot a person runs.
  owner?: string;
  // Only a bot is ever at work.
  status?: BotStatus;
  // What the person is on, of the tasks the viewer may read.
  doing?: string;
}

interface Read {
  teams: Team[];
  people: Person[];
  botsUnread: boolean;
  peopleUnread: boolean;
  presence: { who: string; status: string }[];
  doing: ReadonlyMap<string, string>;
}

const STATUSES = ["online", "away", "offline", "working"] as const;

// An organization's teams and who they hold, read once and again when
// something here changes them. Each team's members are a read of their
// own, which fills in as it answers.
export function useTeams(port: TeamsPort, org: string) {
  const { why } = useEnv();
  const [data, setData] = useState<Read>();
  const [failure, setFailure] = useState<string>();
  const [members, setMembers] = useState<ReadonlyMap<string, string[] | null>>(
    new Map(),
  );
  const [asked, setAsked] = useState(0);
  const [denied, setDenied] = useState<ReadonlySet<string>>(new Set());

  // biome-ignore lint/correctness/useExhaustiveDependencies: rereads
  useEffect(() => {
    let current = true;
    const stale = () => !current;
    // What is not the teams themselves leaves them drawn where it did
    // not answer: a face with no name or no mark.
    const or = <T>(work: Promise<T>, none: T) => work.catch(() => none);
    Promise.all([
      port.teams(org),
      or(port.members(org), undefined),
      or(port.teamBots(org), null),
      or(port.presence(org), []),
      port.doing ? or(port.doing(org), undefined) : undefined,
      port.botsPartly ? or(port.botsPartly(org), true) : false,
    ]).then(
      ([teams, people, bots, presence, doing, partly]) => {
        if (!current) return;
        setData({
          teams,
          presence,
          doing: doing ?? new Map(),
          botsUnread: !bots || partly,
          peopleUnread: !people,
          people: [
            ...(people ?? []).map((one) => ({
              id: one.id,
              name: one.name,
              role: one.role,
              you: one.you,
              bot: false,
            })),
            ...(bots ?? []).map((one) => ({
              id: one.id,
              name: one.name,
              owner: one.owner,
              bot: true,
            })),
          ],
        });
        setFailure(undefined);
        // A team gone since is forgotten; one read before keeps its
        // members until it answers again.
        setMembers(
          (now) =>
            new Map(
              teams.flatMap(({ id }) => {
                const found = now.get(id);
                return found ? [[id, found]] : [];
              }),
            ),
        );
        if (port.denied)
          port
            .denied(
              org,
              teams.map(({ id }) => id),
            )
            .then(
              (found) => current && setDenied(found),
              // Not knowing leaves each change to the platform.
              () => current && setDenied(new Set()),
            );
        void readMembers(
          teams,
          (team) => port.teamMembers(org, team),
          (team, found) => setMembers((now) => new Map(now).set(team, found)),
          stale,
        );
      },
      (error) => current && setFailure(why(error)),
    );
    return () => {
      current = false;
    };
  }, [port, org, asked, why]);

  const refresh = useCallback(() => setAsked((n) => n + 1), []);

  const people = useMemo(() => {
    const status = new Map(data?.presence.map((p) => [p.who, p.status]));
    return new Map(
      (data?.people ?? []).map((one): [string, Person] => [
        one.id,
        {
          ...one,
          status: STATUSES.find((s) => s === status.get(one.id)),
          doing: data?.doing.get(one.id),
        },
      ]),
    );
  }, [data]);
  const tree = useMemo(() => teamTree(data?.teams ?? []), [data]);
  // Whether the account is known not to have `act`, on a team or, for a
  // new one and for access, on the organization.
  const may = useCallback(
    (act: TeamAct, team?: Team) =>
      !denied.has(
        act === "create" || act === "access" || !team
          ? act
          : `${act}:${team.id}`,
      ),
    [denied],
  );
  // Someone a team holds whom no list names goes by the end of their
  // name.
  const person = useCallback(
    (id: string): Person =>
      people.get(id) ?? {
        id,
        name: id.split(/[/:]/).pop() || id,
        bot: /(^|\/)bot\//.test(id),
      },
    [people],
  );

  return {
    teams: data?.teams,
    tree,
    people,
    person,
    members,
    botsUnread: !!data?.botsUnread,
    peopleUnread: !!data?.peopleUnread,
    may,
    failure,
    refresh,
  };
}

export type Teamwork = ReturnType<typeof useTeams>;
