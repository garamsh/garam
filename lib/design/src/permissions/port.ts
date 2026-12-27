// What an organization's permission rules are read and changed by. Each
// app answers these its own way.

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
}

export interface PermissionsPort {
  rules: (org: string) => Promise<{ items: Rule[]; mayCreate: boolean }>;
  remove: (org: string, rule: string) => Promise<void>;
}
