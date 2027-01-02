import { parseBotLook } from "@garam/design/lib/bot-look";
import type {
  Bots,
  LibraryOrg,
  LibraryPort,
  OrgLibrarySkill,
  OrgShelf,
  Origin,
  OwnSkill,
  SkillRef,
} from "@garam/design/skills/library-port";
import type { SkillTarget } from "@garam/design/skills/port";

import { State } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/skill/catalog";
import { Kind as ParticipantKind } from "../core/hub";
import type { SkillCalls } from "../core/skillAdmin";
import type { LibraryCalls } from "../core/skillLibrary";
import { skillsPort } from "./skillsPort";
import { answeredInTime } from "../core/tasks";

type Kept = Awaited<ReturnType<LibraryCalls["skills"]>>[number];
type Import = Parameters<LibraryCalls["preview"]>[0];
type Target = Parameters<LibraryCalls["give"]>[1];

// The time Go gives for never.
const NEVER = "0001-01-01";

const target = (bots: Bots): Target =>
  bots === "all"
    ? { allBots: true, bots: [] }
    : { allBots: false, bots: [...bots] };

const orgTarget = (of: SkillTarget) =>
  of.all ? { all: true } : { teams: of.teams ?? [] };

const imported = (
  from: Exclude<SkillRef, { kind: "public" | "org" }>,
): Import =>
  (from.kind === "github"
    ? { kind: "github", url: from.url, path: from.path ?? "" }
    : { kind: "file", url: "", path: "" }) as Import;

function origin(kept: Kept): Origin {
  const { source } = kept;
  const kind = kept.kind as string as Origin["kind"];
  if (kind === "own" || kind === "file") return { kind };
  return {
    kind,
    author: source.author,
    repository: source.url,
    path: source.path,
    commit: source.commit,
    version: kind === "public" ? source.version : undefined,
    license: source.license
      ? { spdx: source.license, text: source.licenseText ?? "" }
      : undefined,
  };
}

const own = (kept: Kept): OwnSkill => ({
  id: kept.id,
  sha256: kept.seen,
  name: kept.name,
  summary: kept.summary,
  body: kept.body,
  origin: origin(kept),
  bots: kept.allBots ? "all" : (kept.bots ?? []),
  newer: kept.newer
    ? {
        version: kept.newer.version,
        name: kept.newer.name,
        summary: kept.newer.summary,
        body: kept.newer.body,
        sha256: kept.newer.seen,
      }
    : undefined,
});

// What the list of the person's skills names an organization's skill
// by, apart from the ID of one kept here.
const ORG = "org:";

export const orgSkillID = (org: string, skill: string) =>
  `${ORG}${org}/${skill}`;

// The organization and the skill such an ID names, and nothing for one
// kept here.
export function orgSkillOf(id: string) {
  if (!id.startsWith(ORG)) return undefined;
  const at = id.indexOf("/");
  return { org: id.slice(ORG.length, at), skill: id.slice(at + 1) };
}

type Referred = Awaited<ReturnType<LibraryCalls["orgReferences"]>>[number];

const referred = (one: Referred, orgName: string): OwnSkill => ({
  id: orgSkillID(one.org, one.skill),
  // Handed back nowhere: a newer version carries its own.
  sha256: "",
  name: one.name,
  summary: one.summary,
  body: one.body,
  origin: {
    kind: "org",
    org: orgName,
    orgID: one.org,
    skill: one.skill,
    version: one.state ? undefined : one.version,
  },
  bots: one.allBots ? "all" : (one.bots ?? []),
  state: (one.state || undefined) as OwnSkill["state"],
  newer: one.newer
    ? {
        version: one.newer.version,
        name: one.newer.name,
        summary: one.newer.summary,
        body: one.newer.body,
        sha256: one.newer.seen,
      }
    : undefined,
});

// How long the organizations' names are waited for. The person's own
// skills are listed with theirs, so a garam that does not answer holds
// them back no longer than this.
export const NAMES_WAIT = 5_000;

const unanswered = (error: unknown) => {
  console.error(error);
  return [];
};

// The organizations' skills turned on, each under its organization's
// name. What cannot be read takes nothing else out of the list.
export async function orgSkills(calls: LibraryCalls): Promise<OwnSkill[]> {
  const turnedOn = await answeredInTime(calls.orgReferences()).catch(
    unanswered,
  );
  if (!turnedOn.length) return [];
  const joined = await answeredInTime(calls.organizations(), NAMES_WAIT).catch(
    unanswered,
  );
  return turnedOn.map((one) =>
    referred(one, joined.find((org) => org.id === one.org)?.name ?? one.org),
  );
}

// The desktop's answers to the skill library. The `sha256` of a skill
// shown is what the core is handed back to add it, which covers the
// name, the line and the version besides the text. account is who is
// signed in; skills is absent where the app reads no organization's.
export function libraryPort(
  calls: LibraryCalls,
  language: "ko" | "en",
  account?: string,
  skills?: SkillCalls,
): LibraryPort {
  // The organizations the account may apply a public skill to: none
  // where the server takes none.
  const orgs = async (): Promise<LibraryOrg[]> => {
    if (!account || !skills) return [];
    const joined = await answeredInTime(calls.organizations());
    if (!joined.length) return [];
    if (!(await answeredInTime(calls.takesPublic(account)))) return [];
    const each = await Promise.all(
      joined.map(async (org): Promise<LibraryOrg[]> => {
        try {
          const list = await answeredInTime(skills.list(account, org.id));
          if (!list.mayApply) return [];
          const teams = await answeredInTime(calls.teams(org.id));
          return [
            {
              id: org.id,
              name: org.name,
              teams: teams.map((team) => ({ id: team.grn, name: team.name })),
            },
          ];
        } catch (error) {
          // One organization unread leaves the others offered.
          console.error(error);
          return [];
        }
      }),
    );
    return each.flat();
  };

  // What the person's organizations have on, which their own bots may
  // be given.
  const offered = async (): Promise<OrgLibrarySkill[]> => {
    if (!account || !skills) return [];
    // The public list is shown whatever becomes of this read.
    const [joined, turnedOn] = await Promise.all([
      answeredInTime(calls.organizations()),
      answeredInTime(calls.orgReferences()),
    ]).catch((error: unknown) => {
      console.error(error);
      return [[], []] as const;
    });
    const each = await Promise.all(
      joined.map(async (org) => {
        try {
          const list = await answeredInTime(skills.list(account, org.id));
          return (list.items ?? [])
            .filter((one) => one.on && one.version)
            .map((one): OrgLibrarySkill => {
              const kept = turnedOn.find(
                (ref) => ref.org === org.id && ref.skill === one.id,
              );
              return {
                id: one.id,
                org: org.id,
                orgName: org.name,
                name: one.name,
                summary: one.summary,
                target: org.name,
                added: !!kept,
                bots: kept && (kept.allBots ? "all" : (kept.bots ?? [])),
                accepted: kept?.version,
              };
            });
        } catch (error) {
          // One organization unread leaves the others offered.
          console.error(error);
          return [];
        }
      }),
    );
    return each.flat();
  };

  // The skills of every organization the account is in. One unread
  // leaves the others listed.
  const held = async (): Promise<OrgShelf[]> => {
    if (!account || !skills) return [];
    const joined = await answeredInTime(calls.organizations());
    const answers = skillsPort(skills, account);
    const each = await Promise.all(
      joined.map(async (org): Promise<OrgShelf[]> => {
        try {
          const [list, teams] = await Promise.all([
            answers.skills(org.id),
            answers.teams(org.id).catch(() => undefined),
          ]);
          return [{ id: org.id, name: org.name, skills: list.items, teams }];
        } catch (error) {
          console.error(error);
          return [];
        }
      }),
    );
    return each.flat();
  };

  return {
    held,
    browse: async () => {
      const [list, organization] = await Promise.all([
        answeredInTime(calls.public()),
        offered(),
      ]);
      return {
        public: (list.items ?? []).map((item) => ({
          id: item.id,
          version: item.version,
          sha256: item.seen,
          name: item.name[language],
          summary: item.summary[language],
          body: item.body,
          categories: (item.categories ?? []) as never,
          left: item.left,
          author: item.source.author,
          repository: item.source.repository,
          path: item.source.path,
          commit: item.source.commit,
          license: { spdx: item.license.spdx, text: item.license.text },
          added: item.added,
        })),
        publicAsOf: String(list.readAt).startsWith(NEVER)
          ? undefined
          : String(list.readAt),
        publicUnreadable: list.state === State.Unreadable,
        organization,
      };
    },
    reread: () => answeredInTime(calls.readPublic()),
    add: async ({ source, sha256, to }) => {
      if (source.kind === "public") {
        const ref = { id: source.id, seen: sha256 };
        if ("bots" in to) return calls.addPublic(ref, target(to.bots));
        return calls.addPublicToOrg(
          account!,
          to.org,
          ref,
          orgTarget(to.target),
        );
      }
      // Anything else is for the person's own bots alone.
      if (!("bots" in to)) throw new Error("not offered");
      if (source.kind === "org")
        return calls.addOrg(
          account ?? "",
          source.org,
          source.skill,
          sha256,
          target(to.bots),
        );
      return calls.addPreviewed(imported(source), sha256, target(to.bots));
    },
    preview: async (source) => {
      if (source.kind === "org") {
        const shown = await answeredInTime(
          calls.previewOrg(source.org, source.skill),
        );
        const joined = await answeredInTime(calls.organizations());
        return {
          ref: source,
          sha256: shown.seen,
          name: shown.name,
          summary: shown.summary,
          body: shown.body,
          left: 0,
          origin: {
            kind: "org",
            org: joined.find((org) => org.id === source.org)?.name,
            version: shown.version,
          },
        };
      }
      // A file picker waits for the person, so no time is set.
      const answer = await calls.preview(imported(source));
      if (answer.choose) return { choose: answer.choose };
      const shown = answer.preview;
      if (!shown) return undefined;
      const from = shown.from;
      const github = (from.kind as string) === "github";
      return {
        ref: github
          ? { kind: "github", url: from.url, path: from.path }
          : { kind: "file" },
        sha256: shown.seen,
        name: shown.name,
        summary: shown.summary,
        body: shown.body,
        left: shown.source.left ?? 0,
        commitNamed: shown.commitNamed,
        origin: github
          ? {
              kind: "github",
              author: shown.source.author,
              repository: shown.source.url,
              path: shown.source.path,
              commit: shown.source.commit,
            }
          : { kind: "file" },
      };
    },
    mine: async () => {
      const [kept, turnedOn] = await Promise.all([
        answeredInTime(calls.skills()),
        orgSkills(calls),
      ]);
      return [...kept.map(own), ...turnedOn];
    },
    save: ({ id, name, summary, body }) =>
      id
        ? calls.edit(id, { name, summary, body })
        : calls.create({ name, summary, body }, target([])),
    retarget: (id, bots) => {
      const at = orgSkillOf(id);
      return at
        ? calls.giveOrg(account ?? "", at.org, at.skill, target(bots))
        : calls.give(id, target(bots));
    },
    takeVersion: ({ id, sha256 }) => {
      const at = orgSkillOf(id);
      return at
        ? calls.takeOrgVersion(account ?? "", at.org, at.skill, sha256)
        : calls.takeVersion(id, sha256);
    },
    remove: (id) => {
      const at = orgSkillOf(id);
      return at
        ? calls.removeOrg(account ?? "", at.org, at.skill)
        : calls.remove(id);
    },
    bots: async () => {
      const all = (await answeredInTime(calls.participants())).filter(
        (one) => one.kind === ParticipantKind.KindBot,
      );
      const theirs = new Set(
        await answeredInTime(calls.ownBots(all.map((one) => one.id))),
      );
      return all
        .filter((one) => theirs.has(one.id))
        .map((one) => ({
          id: one.id,
          name: one.name,
          look: parseBotLook(one.look, one.id),
          about: one.role,
        }));
    },
    orgs,
  };
}
