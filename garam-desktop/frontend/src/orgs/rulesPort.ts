import type { RuleDraft } from "@garam/design/permissions/editor";
import { KIND_OF } from "@garam/design/permissions/editor";
import type {
  CheckOutcome,
  Choices,
  EditorNames,
  NameList,
  PolicyDraft,
  Target,
} from "@garam/design/permissions/model";
import type {
  Effect,
  PermissionsPort,
  Rule,
  RuleBody,
} from "@garam/design/permissions/port";
import type {
  TrialAnswer,
  TrialOutcome,
} from "@garam/design/permissions/trial";

import type * as administration from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/administration";
import type { Core } from "../core/place";
import type { Word } from "../messages.en";

export type RulesCore = Pick<
  Core,
  | "policies"
  | "checkPermissions"
  | "rule"
  | "ruleNames"
  | "checkRule"
  | "tryRule"
  | "createRule"
  | "saveRuleVersion"
  | "activateRule"
  | "useRuleVersion"
  | "deleteRule"
>;

type Kind = "permit" | "guardrail" | "role-link";

const effectOf = (kind: string): Effect =>
  kind === "guardrail" ? "block" : "allow";

// The action that creates each kind a person writes, and the ones a
// write on a stored rule of each kind is taken as, both asked on the
// organization.
const CREATE_ACTION = {
  guardrail: "iam:policy.create",
  permit: "iam:permit.write",
} as const;

const WRITE_ACTION: Record<Kind, { write: string; remove: string }> = {
  "role-link": { write: "iam:policy.attach", remove: "iam:policy.detach" },
  guardrail: { write: "iam:policy.update", remove: "iam:policy.delete" },
  permit: { write: "iam:permit.write", remove: "iam:policy.delete" },
};

const writeActions = (kind: string) =>
  WRITE_ACTION[kind as Kind] ?? WRITE_ACTION.permit;

// The actions asked about, and those the person is known to be denied.
async function denied(core: RulesCore, org: string): Promise<Set<string>> {
  const actions = new Set([
    ...Object.values(CREATE_ACTION),
    ...Object.values(WRITE_ACTION).flatMap(({ write, remove }) => [
      write,
      remove,
    ]),
  ]);
  const answers = await core.checkPermissions(
    org,
    [...actions].map((action) => ({
      action,
      resourceType: "",
      resource: "",
    })),
  );
  return new Set(
    answers.filter((one) => one.decision === "deny").map((one) => one.action),
  );
}

function ruleOf(policy: administration.Policy, no: Set<string>): Rule {
  const made = policy.managedBy !== "";
  return {
    id: policy.id,
    name: policy.name,
    effect: effectOf(policy.kind),
    draft: policy.status === "draft",
    origin: made ? policy.managedBy : undefined,
    removable: !made && !no.has(writeActions(policy.kind).remove),
  };
}

function targetOf(target: administration.Target): Target {
  return {
    entity: target.entity ?? undefined,
    within: target.within ?? undefined,
    kind: target.kind || undefined,
  };
}

function choicesOf(read: administration.Choices): Choices {
  return {
    who: (read.who ?? []).map(targetOf),
    actions: read.actions ?? [],
    where: (read.where ?? []).map(targetOf),
    when: read.when ?? [],
  };
}

function sent(choices: Choices): administration.Choices {
  const target = (one: Target): administration.Target => ({
    entity: one.entity ?? null,
    within: one.within ?? null,
    kind: one.kind ?? "",
  });
  return {
    who: choices.who.map(target),
    actions: choices.actions,
    where: choices.where.map(target),
    when: choices.when,
  };
}

const problemsOf = (found: administration.Problem[] | null) =>
  (found ?? []).map((one) => ({
    message: one.message,
    line: one.line || undefined,
    column: one.column || undefined,
  }));

export async function checkRule(
  core: RulesCore,
  org: string,
  kind: string,
  draft: PolicyDraft,
): Promise<CheckOutcome> {
  const found = await core.checkRule(org, {
    kind,
    text: "text" in draft ? draft.text : null,
    choices: "choices" in draft ? sent(draft.choices) : null,
  });
  if (found.status === "busy") return { status: "busy" };
  if (found.status !== "ok") return { status: "failed" };
  return {
    status: "ok",
    problems: problemsOf(found.problems),
    choices: found.choices ? choicesOf(found.choices) : undefined,
    text: found.text ?? undefined,
  };
}

async function namesOf(core: RulesCore, org: string): Promise<EditorNames> {
  const read = await core.ruleNames(org);
  const catalogue = (read.catalogue ?? []).map((action) => ({
    name: action.name,
    principals: action.principals ?? [],
    resources: action.resources ?? [],
  }));
  return {
    org: read.org,
    members: read.members ?? [],
    teams: read.teams ?? [],
    bots: read.bots ?? [],
    projects: read.projects ?? [],
    installations: read.installations ?? [],
    operators: read.operators ?? [],
    clusters: read.clusters ?? [],
    actions: catalogue.map((action) => action.name),
    catalogue,
    unread: (read.unread ?? []) as NameList[],
  };
}

// More stored versions than this are compared as they were written: each
// one laid out is a check, and a person has sixty a minute (ADR-0438).
const MOST_LAID_OUT = 10;

// Texts as the editor lays one out, all of them or none, so that two
// compared differ in what they say and not in how they are laid out.
async function layOut(
  core: RulesCore,
  org: string,
  kind: string,
  texts: string[],
): Promise<string[]> {
  const laid = await Promise.all(
    texts.map(async (text) => {
      const found = await checkRule(core, org, kind, { text });
      return found.status === "ok" ? found.text : undefined;
    }),
  );
  return laid.every((text) => text !== undefined) ? laid : texts;
}

const ROLE_WORDS: Record<string, Word> = {
  owner: "permissions.link.role.owner",
  admin: "permissions.link.role.admin",
  member: "permissions.link.role.member",
  worker: "permissions.link.role.worker",
};

const lastPart = (grn: string) => grn.slice(grn.lastIndexOf("/") + 1);

/** This app's answers to the permissions screens. */
export function rulesPort(
  core: RulesCore,
  t: (word: Word) => string,
): PermissionsPort {
  return {
    names: (org) => namesOf(core, org),
    rules: async (org) => {
      const [policies, no] = await Promise.all([
        core.policies(org),
        denied(core, org),
      ]);
      return {
        items: policies.map((policy) => ruleOf(policy, no)),
        mayCreate: Object.values(CREATE_ACTION).some(
          (action) => !no.has(action),
        ),
      };
    },
    rule: async (org, id) => {
      const [read, no, names] = await Promise.all([
        core.rule(org, id),
        denied(core, org),
        namesOf(core, org),
      ]);
      const { policy } = read;
      const versions = read.versions ?? [];
      const named = new Map(
        [
          names.org,
          ...names.members,
          ...names.teams,
          ...names.bots,
          ...names.projects,
        ].map((one) => [one.grn, one.name]),
      );
      const nameOf = (grn: string) => named.get(grn) ?? lastPart(grn);

      // The current text is read into choices, and laid out with the
      // rest so that two compared differ in what they say.
      const current = versions.find(
        (one) => one.version === policy.version,
      )?.body;
      const checked =
        current && current.kind !== "role-link"
          ? await checkRule(core, org, current.kind, { text: current.text })
          : undefined;
      const stored = versions.map((one) => one.body.text);
      const texts =
        checked?.status === "ok" &&
        checked.text !== undefined &&
        versions.length > 1 &&
        versions.length <= MOST_LAID_OUT
          ? await layOut(core, org, policy.kind, stored)
          : stored;

      return {
        rule: ruleOf(policy, no),
        current: policy.version,
        versions: versions.map((one, at) => {
          const link = one.body.roleLink;
          const ok =
            one.version === policy.version && checked?.status === "ok"
              ? checked
              : undefined;
          const body: RuleBody = link
            ? {
                kind: "role",
                role: Object.hasOwn(ROLE_WORDS, link.role)
                  ? t(ROLE_WORDS[link.role])
                  : link.role,
                subject: nameOf(link.principal),
                over: nameOf(link.resource),
              }
            : {
                kind: "text",
                text: ok?.text ?? texts[at],
                choices: ok?.choices,
              };
          return {
            version: one.version,
            author: nameOf(one.createdBy),
            body,
          };
        }),
        names,
        mayWrite:
          policy.managedBy === "" && !no.has(writeActions(policy.kind).write),
      };
    },
    activate: (org, rule) => core.activateRule(org, rule),
    use: (org, rule, version) => core.useRuleVersion(org, rule, version),
    remove: (org, rule) => core.deleteRule(org, rule),
    // The core asks one permission at a time, so the question's are
    // asked in turn; any that cannot be answered answers for all.
    ask: async (org, of, question): Promise<TrialOutcome> => {
      const decision = (value: string) =>
        value === "allow" || value === "deny" || value === "unknown"
          ? value
          : undefined;
      const results: TrialAnswer[] = [];
      for (const action of question.actions) {
        const found = await core.tryRule(org, {
          kind: KIND_OF[of.effect],
          text: of.text,
          policy: of.rule ?? "",
          subject: question.subject,
          action,
          resource: question.resource,
          context: question.context ?? {},
        });
        if (found.status === "busy") return { status: "busy" };
        if (found.status === "nothing") return { status: "nothing" };
        if (found.status !== "ok") return { status: "failed" };
        const problems = problemsOf(found.problems);
        if (problems.length > 0) {
          return { status: "ok", problems, results: [] };
        }
        results.push({
          action,
          needs: found.needs ?? [],
          now: decision(found.now),
          applied: decision(found.applied),
          forOwner: found.forOwner
            ? {
                now: decision(found.forOwner.now) ?? "unknown",
                applied: decision(found.forOwner.applied) ?? "unknown",
              }
            : undefined,
        });
      }
      return { status: "ok", problems: [], results };
    },
  };
}

/** Which kinds the person is not known to be denied creating. */
export async function mayCreate(core: RulesCore, org: string) {
  const no = await denied(core, org);
  return {
    allow: !no.has(CREATE_ACTION.permit),
    block: !no.has(CREATE_ACTION.guardrail),
  };
}

export const createRule = (core: RulesCore, org: string, draft: RuleDraft) =>
  core.createRule(org, draft.name, KIND_OF[draft.effect], draft.text);

export const saveRule = (
  core: RulesCore,
  org: string,
  rule: string,
  draft: RuleDraft,
) => core.saveRuleVersion(org, rule, KIND_OF[draft.effect], draft.text);
