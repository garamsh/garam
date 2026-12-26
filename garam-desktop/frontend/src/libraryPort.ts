import { parseBotLook } from "@garam/design/lib/bot-look";
import type {
  Bots,
  LibraryOrg,
  LibraryPort,
  Origin,
  OwnSkill,
  SkillRef,
} from "@garam/design/skills/library-port";
import type { SkillTarget } from "@garam/design/skills/port";

import { State } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/skill/catalog";
import { Kind as ParticipantKind } from "./hub";
import type { SkillCalls } from "./skillAdmin";
import type { LibraryCalls } from "./skillLibrary";
import { answeredInTime } from "./tasks";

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

  return {
    browse: async () => {
      const list = await answeredInTime(calls.public());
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
        organization: [],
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
      // Anything else is kept for the person's own bots alone.
      if (source.kind === "org" || !("bots" in to))
        throw new Error("not offered");
      return calls.addPreviewed(imported(source), sha256, target(to.bots));
    },
    preview: async (source) => {
      if (source.kind === "org") return undefined;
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
    mine: async () => (await answeredInTime(calls.skills())).map(own),
    save: ({ id, name, summary, body }) =>
      id
        ? calls.edit(id, { name, summary, body })
        : calls.create({ name, summary, body }, target([])),
    retarget: (id, bots) => calls.give(id, target(bots)),
    takeVersion: ({ id, sha256 }) => calls.takeVersion(id, sha256),
    remove: (id) => calls.remove(id),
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
