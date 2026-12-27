// What an organization's permission rules are read and changed by. Each
// app answers these its own way.
import type { Choices, EditorNames } from "./model";
import type { TrialOutcome, TrialQuestion } from "./trial";

export type Effect = "allow" | "block";

export interface Rule {
  id: string;
  name: string;
  effect: Effect;
  draft: boolean;
  // What wrote the rule for something else; absent on a rule a person
  // wrote. A value not known here is still a rule nobody wrote.
  origin?: string;
  // Whether the caller may delete it. A rule with an origin is changed
  // where it was made, and is not.
  removable: boolean;
  // When it was last changed and, where a person wrote what it says, who
  // by name. Absent where the app is not told.
  changed?: { at: string; by?: string };
  // Who it is about, what they may do and over what. Absent where the
  // app is not told.
  says?: RuleSays;
}

export type RuleSays =
  // As the policy service reads the rule's text into choices.
  | { kind: "choices"; choices: Choices }
  // A role given to someone over something, each by name.
  | { kind: "role"; role: string; subject: string; over: string }
  // A text the choices cannot say.
  | { kind: "code"; terms?: readonly string[] };

export type RuleBody =
  // The text the policy service holds, and the choices it reads from it
  // where it can.
  | { kind: "text"; text: string; choices?: Choices }
  // A role given to someone over something, each by name.
  | { kind: "role"; role: string; subject: string; over: string };

export interface RuleVersion {
  version: number;
  // Who wrote it, by name.
  author: string;
  body: RuleBody;
}

export interface RuleDetail {
  rule: Rule;
  // The version the rule decides by once it is in use.
  current: number;
  versions: RuleVersion[];
  names: EditorNames;
  mayWrite: boolean;
}

// The text a trial is asked of, as it would stand once applied.
export interface TrialText {
  // The stored rule the text would replace or put in use; absent for
  // one not yet made.
  rule?: string;
  effect: Effect;
  text: string;
}

export interface PermissionsPort {
  // What a rule can be written from.
  names: (org: string) => Promise<EditorNames>;
  ask: (
    org: string,
    of: TrialText,
    question: TrialQuestion,
  ) => Promise<TrialOutcome>;
  rule: (org: string, rule: string) => Promise<RuleDetail>;
  // Puts a draft in use.
  activate: (org: string, rule: string) => Promise<void>;
  // Makes a rule in use a draft again, which decides nothing until it is
  // activated. Absent where the app cannot.
  stop?: (org: string, rule: string) => Promise<void>;
  // Makes a stored version the current one.
  use: (org: string, rule: string, version: number) => Promise<void>;
  // With the names the rules' choices are said in, where they have any.
  rules: (
    org: string,
  ) => Promise<{ items: Rule[]; mayCreate: boolean; names?: EditorNames }>;
  remove: (org: string, rule: string) => Promise<void>;
}
