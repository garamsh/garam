// What the skill library is read and changed by (ADR-0431). Each app
// answers these its own way; what an app cannot do it leaves out, and
// the screens draw no control for it.

import type { BotLook } from "../lib/bot-look";
import type { Named, Skill, SkillTarget, SkillText } from "./port";

export const CATEGORIES = [
  "docs",
  "mail",
  "calendar",
  "research",
  "support",
  "development",
  "design",
] as const;

export type Category = (typeof CATEGORIES)[number];

export interface License {
  spdx: string;
  text: string;
}

export interface Origin {
  // "own" was written here; "org" is an organization's.
  kind: "public" | "github" | "file" | "own" | "org";
  author?: string;
  // An address, "https://github.com/owner/repository".
  repository?: string;
  path?: string;
  commit?: string;
  version?: number;
  license?: License;
  // The organization's name, its ID and the skill's, for "org".
  org?: string;
  orgID?: string;
  skill?: string;
}

// An entry of the public list, in the person's language.
export interface PublicSkill extends SkillText {
  id: string;
  version: number;
  sha256: string;
  categories: Category[];
  // How many programs and other files were left out.
  left: number;
  author: string;
  repository: string;
  path: string;
  commit: string;
  license: License;
  added?: boolean;
}

export interface OrgLibrarySkill {
  id: string;
  org: string;
  orgName: string;
  name: string;
  summary: string;
  // Who is given it, in words.
  target: string;
  added?: boolean;
  // Which of the person's own bots are given it, where the app keeps
  // that.
  bots?: Bots;
  // The version those bots read.
  accepted?: number;
}

// Whether adding the text shown moves bots that already read the skill,
// at the accepted version, to a newer one.
export const raises = (preview: { origin: Origin }, accepted?: number) =>
  preview.origin.kind === "org" &&
  !!accepted &&
  (preview.origin.version ?? 0) > accepted;

// What a skill is added from.
export type SkillRef =
  | { kind: "public"; id: string; version: number }
  | { kind: "github"; url: string; path?: string }
  | { kind: "file" }
  | { kind: "org"; org: string; skill: string };

// A text shown before it is added.
export interface SkillPreview extends SkillText {
  ref: SkillRef;
  sha256: string;
  left: number;
  origin: Origin;
  // The address named the commit itself, which is not checked to be on
  // a branch of the repository.
  commitNamed?: boolean;
}

// Every bot of the person's, or those named.
export type Bots = "all" | string[];

export interface OwnSkill extends SkillText {
  id: string;
  sha256: string;
  origin: Origin;
  bots: Bots;
  // A newer version of the public list, where there is one.
  newer?: SkillText & { version: number; sha256: string };
  // An organization's skill whose words were not read, which has none:
  // "gone" where the organization no longer gives it, "unread" where it
  // could not be read just now, "denied" where the person may not read it.
  state?: "gone" | "unread" | "denied";
}

export interface LibraryBot {
  // A GRN.
  id: string;
  name: string;
  look?: BotLook;
  // Its role and introduction, which what suits it is chosen from.
  about: string;
}

// An organization the person may apply skills of.
export interface LibraryOrg {
  id: string;
  name: string;
  // How many bots it has, where known.
  bots?: number;
  teams: Named[];
}

// An organization the person is in, with its skills.
export interface OrgShelf {
  id: string;
  name: string;
  skills: Skill[];
  // Absent where they could not be read.
  teams?: Named[];
}

export type AddTo = { bots: Bots } | { org: string; target: SkillTarget };

export interface LibraryPort {
  browse: () => Promise<{
    public: PublicSkill[];
    // When the public list was last read.
    publicAsOf?: string;
    organization: OrgLibrarySkill[];
    // The list is of a format this app does not read.
    publicUnreadable?: boolean;
  }>;
  // Reads the public list anew, however lately it was tried.
  reread?: () => Promise<unknown>;
  // Refused as changed where the text is no longer what was shown.
  add: (of: {
    source: SkillRef;
    sha256: string;
    to: AddTo;
  }) => Promise<unknown>;
  // The text of what is not in the public list. A repository with more
  // than one skill answers their paths to choose from; a file picker
  // left without a choice answers nothing.
  preview?: (
    source: Exclude<SkillRef, { kind: "public" }>,
  ) => Promise<SkillPreview | { choose: string[] } | undefined>;
  // The person's own, which only the desktop app keeps.
  mine?: () => Promise<OwnSkill[]>;
  // Writes a new one, or changes one written here.
  save?: (
    own: SkillText & { id?: string; sha256?: string },
  ) => Promise<unknown>;
  retarget?: (id: string, bots: Bots) => Promise<unknown>;
  // `sha256` is the newer text that was shown.
  takeVersion?: (of: { id: string; sha256: string }) => Promise<unknown>;
  remove?: (id: string) => Promise<unknown>;
  // The person's own bots.
  bots?: () => Promise<LibraryBot[]>;
  orgs?: () => Promise<LibraryOrg[]>;
  // Each organization's skills as any member reads them.
  held?: () => Promise<OrgShelf[]>;
}
