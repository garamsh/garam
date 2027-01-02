// What an organization's skills are read and changed by (ADR-0429).
// Each app answers these its own way, for who may apply them.

// Every bot of the organization, or the bots in the teams named.
export interface SkillTarget {
  all?: boolean;
  teams?: string[];
  // The bots named by themselves.
  bots?: string[];
  // There are teams the caller may not read, which a change leaves.
  others?: boolean;
}

export interface Skill {
  // The ID of its page.
  id: string;
  name: string;
  summary: string;
  page: "here" | "trash" | "gone";
  on: boolean;
  // Both absent where it was never applied.
  target?: SkillTarget;
  version?: number;
  // Whether the page differs from the version in use, and if so who
  // last changed it, by GRN, and when.
  changed?: boolean;
  changedBy?: string;
  changedAt?: string;
}

// What a bot is given of a version.
export interface SkillText {
  name: string;
  summary: string;
  body: string;
}

export interface SkillDetail extends Skill {
  // What applying the page now would give. Absent where the caller may
  // not read the page.
  draft?: SkillText & {
    pageVersion: number;
    // The files and pictures that bots are not given.
    left: number;
  };
  versions?: { version: number; appliedBy: string; appliedAt: string }[];
}

// A skill that waits for the owner of a seat's bot.
export interface WaitingSkill {
  skill: string;
  // The version in use.
  version: number;
  name: string;
  body: string;
  // A GRN.
  appliedBy: string;
  appliedAt: string;
  // What the bot is given now; absent where it is given none.
  accepted?: { version: number; name: string; body: string };
}

export interface SeatSkillsPort {
  waiting: (org: string, seat: string) => Promise<WaitingSkill[]>;
  // One skill at the version that was shown.
  accept: (
    org: string,
    seat: string,
    of: { skill: string; version: number },
  ) => Promise<unknown>;
  members: (org: string) => Promise<Named[]>;
}

export interface Named {
  // A GRN.
  id: string;
  name: string;
}

export interface SkillsPort {
  // Every skill, a page of the answer after another.
  skills: (org: string) => Promise<{ mayApply: boolean; items: Skill[] }>;
  skill: (org: string, skill: string) => Promise<SkillDetail>;
  version: (org: string, skill: string, version: number) => Promise<SkillText>;
  // Makes the skill's page.
  create: (org: string, title: string) => Promise<{ id: string }>;
  // `seen` is the version in use the caller saw, 0 where there was
  // none. The first application names who gets it.
  apply: (
    org: string,
    skill: string,
    of: { pageVersion: number; seen: number; target?: SkillTarget },
  ) => Promise<unknown>;
  // Switching off names `on` alone; every other change names `seen`.
  change: (
    org: string,
    skill: string,
    change: {
      seen?: number;
      on?: boolean;
      target?: SkillTarget;
      version?: number;
    },
  ) => Promise<unknown>;
  // Only a skill whose page is deleted for good.
  remove: (org: string, skill: string) => Promise<unknown>;
  teams: (org: string) => Promise<Named[]>;
  members: (org: string) => Promise<Named[]>;
}
