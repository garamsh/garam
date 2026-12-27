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
  RuleDid,
} from "@garam/design/permissions/port";
import type { TrialOutcome } from "@garam/design/permissions/trial";

import {
  grnOf,
  grnsIn,
  isPersonGrn,
  ruleName,
  ruleSays,
  type Named,
  type NamedRule,
} from "@garam/design/permissions/naming";

import type * as administration from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/administration";
import type { Core } from "../core/place";
import type { Word } from "../messages.en";

export type RulesCore = Pick<
  Core,
  | "policies"
  | "checkPermissions"
  | "rule"
  | "ruleNames"
  | "ruleHistory"
  | "coworkSpace"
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

type Say = (word: Word, values?: Record<string, string | number>) => string;

// What the list says of a rule is read from.
function namedRule(policy: administration.Policy): NamedRule {
  const covered = policy.documentRule;
  return {
    name: policy.name,
    managedBy: policy.managedBy,
    link: policy.link ?? undefined,
    text: policy.text,
    resource: policy.resource || undefined,
    choices: policy.choices ? choicesOf(policy.choices) : undefined,
    documentRule: covered
      ? {
          kind: covered.kind,
          principals: covered.principals ?? [],
          actions: covered.actions ?? [],
        }
      : undefined,
  };
}

// The app that runs an organization's bots on its clusters.
const CLUSTER_PROGRAM = "garam-bot-connector";

// The pages of the organization's documents by id, those at the top with
// the bots' memory. A title the person cannot read is not listed, so a
// list that cannot be read leaves every document unnamed.
async function pagesOf(core: RulesCore, org: string) {
  const space = core.coworkSpace(org);
  const [listed, top] = await Promise.all([
    space.pages.list(false).then(
      (found) => found.pages,
      () => [],
    ),
    space.children("").catch(() => []),
  ]);
  return new Map<string, { title: string; folder: boolean }>([
    ...top.map(
      (node) => [node.id, { title: node.name, folder: false }] as const,
    ),
    ...listed.map(
      (page) =>
        [
          page.id,
          { title: page.title, folder: page.sheet.folder === true },
        ] as const,
    ),
  ]);
}

// Who and what the GRNs of `rules` are.
async function namedIn(
  core: RulesCore,
  t: Say,
  org: string,
  rules: NamedRule[],
): Promise<Named> {
  const held = rules.flatMap((rule) => [
    ...(rule.link
      ? [rule.link.principal, rule.link.resource]
      : grnsIn(rule.text ?? "")),
    ...(rule.resource ? [rule.resource] : []),
    ...(rule.documentRule?.principals ?? []),
    ...[...(rule.choices?.who ?? []), ...(rule.choices?.where ?? [])].flatMap(
      (target) => target.entity?.grn ?? target.within?.grn ?? [],
    ),
  ]);
  const onDocuments = held.some((grn) => grnOf(grn).type === "document");
  const [known, pages] = await Promise.all([
    namesOf(core, org),
    onDocuments ? pagesOf(core, org) : new Map(),
  ]);
  const things = new Map(
    [known.org, ...known.bots, ...known.teams, ...known.projects].map((one) => [
      one.grn,
      one.name,
    ]),
  );
  const installed = new Map(
    known.installations.map((one) => [grnOf(one.grn).id, one.name]),
  );
  const app = (slug: string) =>
    slug === CLUSTER_PROGRAM
      ? t("permissions.link.name.clusterProgram")
      : (installed.get(slug) ?? t("permissions.link.name.anApp"));
  const members = new Map(known.members.map((one) => [one.grn, one.name]));
  // Where the members were not read nothing says who left.
  const gone = known.unread?.includes("members")
    ? "permissions.link.name.unavailable"
    : "cowork.ui.formerMember";
  const person = (grn: string) =>
    isPersonGrn(grn) ? members.get(grn) || t(gone) : grnOf(grn).id;
  const title = (grn: string) => pages.get(grnOf(grn).id)?.title;
  const thing = (grn: string) => {
    const { type, id } = grnOf(grn);
    return type === "installation" ? app(id) : things.get(grn);
  };
  const documents = [...new Set(held)].flatMap((grn) => {
    if (grnOf(grn).type !== "document") return [];
    const said = title(grn);
    const name =
      said === undefined
        ? t("permissions.link.name.unreadable")
        : said || t("permissions.link.name.untitled");
    return [{ grn, name }];
  });
  return {
    t,
    action: (id) => t(`permissions.action.${id}` as Word) as string | undefined,
    person,
    thing,
    app,
    title,
    folder: (grn) => pages.get(grnOf(grn).id)?.folder ?? false,
    names: { ...known, documents },
  };
}

function ruleOf(
  policy: administration.Policy,
  no: Set<string>,
  named: Named,
  read = namedRule(policy),
): Rule {
  const made = policy.managedBy !== "";
  return {
    id: policy.id,
    name: ruleName(read, named),
    says: ruleSays(read, named),
    changed: policy.updatedAt
      ? {
          at: policy.updatedAt,
          by: policy.updatedBy ? named.person(policy.updatedBy) : undefined,
        }
      : undefined,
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

/** What a write record says was done, where it is one known here. */
function didOf(record: administration.AuditRecord): RuleDid | undefined {
  const { outcome, versionFrom, versionTo, nameFrom, nameTo } = record;
  switch (outcome) {
    case "created":
      return { kind: "created" };
    case "version-added":
      return { kind: "versionAdded", version: versionTo };
    case "activated":
    case "rolled-back":
      return {
        kind: "used",
        version: versionTo,
        from:
          versionFrom > 0 && versionFrom !== versionTo
            ? versionFrom
            : undefined,
      };
    case "deactivated":
      return { kind: "stopped" };
    case "renamed":
      return { kind: "renamed", from: nameFrom, to: nameTo };
    case "removed":
      return { kind: "removed" };
    default:
      return undefined;
  }
}

// The rules a decision rests on, by the names the list calls them. A
// stored name of the platform's is never shown, and a rule of the
// system's has none. A list that cannot be read costs the names alone.
async function called(
  core: RulesCore,
  t: Say,
  org: string,
  results: administration.TriedAction[],
) {
  if (!results.some((one) => one.rules?.length)) return () => "";
  const automatic = () => t("permissions.link.name.automatic");
  try {
    const policies = await core.policies(org);
    const reads = new Map(policies.map((one) => [one.id, namedRule(one)]));
    const named = await namedIn(core, t, org, [...reads.values()]);
    return (id: string) => {
      const read = reads.get(id);
      return read ? ruleName(read, named) : automatic();
    };
  } catch {
    return automatic;
  }
}

/** This app's answers to the permissions screens. */
export function rulesPort(core: RulesCore, t: Say): PermissionsPort {
  return {
    names: (org) => namesOf(core, org),
    rules: async (org) => {
      const [policies, no] = await Promise.all([
        core.policies(org),
        denied(core, org),
      ]);
      const reads = policies.map(namedRule);
      const named = await namedIn(core, t, org, reads);
      return {
        items: policies.map((policy, at) =>
          ruleOf(policy, no, named, reads[at]),
        ),
        mayCreate: Object.values(CREATE_ACTION).some(
          (action) => !no.has(action),
        ),
        names: named.names,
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

      // Only the name is shown here, which no text takes part in.
      const shown = {
        ...namedRule(policy),
        link:
          versions.find((one) => one.version === policy.version)?.body
            .roleLink ?? undefined,
      };
      return {
        rule: ruleOf(policy, no, await namedIn(core, t, org, [shown]), shown),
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
            at: one.createdAt ?? undefined,
            body,
          };
        }),
        names,
        mayWrite:
          policy.managedBy === "" && !no.has(writeActions(policy.kind).write),
      };
    },
    history: async (org, rule, page) => {
      const [answer] = await core.checkPermissions(org, [
        { action: "iam:audit.read", resourceType: "", resource: "" },
      ]);
      if (answer?.decision === "deny") return null;
      const [read, names] = await Promise.all([
        core.ruleHistory(org, rule, page ?? ""),
        namesOf(core, org),
      ]);
      const members = new Map(names.members.map((one) => [one.grn, one.name]));
      const by = (grn: string) => {
        if (!grn) return "garam";
        if (!isPersonGrn(grn)) return grnOf(grn).id;
        return members.get(grn) || t("cowork.ui.formerMember");
      };
      return {
        items: (read.records ?? []).flatMap((record) => {
          const did = record.kind === "write" ? didOf(record) : undefined;
          return did
            ? [
                {
                  id: String(record.id),
                  at: record.firstAt,
                  by: by(record.subject),
                  did,
                },
              ]
            : [];
        }),
        next: read.next || undefined,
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
      const found = await core.tryRule(org, {
        kind: KIND_OF[of.effect],
        text: of.text,
        policy: of.rule ?? "",
        subject: question.subject,
        actions: question.actions,
        resource: question.resource,
        context: question.context ?? {},
      });
      if (found.status === "busy") return { status: "busy" };
      if (found.status === "nothing") return { status: "nothing" };
      if (found.status !== "ok") return { status: "failed" };
      const results = found.results ?? [];
      const nameOf = await called(core, t, org, results);
      return {
        status: "ok",
        problems: problemsOf(found.problems),
        results: results.map((one) => ({
          action: one.action,
          needs: one.needs ?? [],
          now: decision(one.now),
          applied: decision(one.applied),
          forOwner: one.forOwner
            ? {
                now: decision(one.forOwner.now) ?? "unknown",
                applied: decision(one.forOwner.applied) ?? "unknown",
              }
            : undefined,
          rules: one.rules?.map(({ id }) => ({ id, name: nameOf(id) })),
        })),
      };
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
