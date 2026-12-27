// What a list of permission rules calls each rule and says it covers, for
// a rule the platform wrote and one the choices cannot say. Each app
// answers who and what a GRN is; the words are the screens'.
import type { Choices, EditorNames, Target } from "./model";
import type { RuleSays } from "./port";

export type NamingWord =
  | `permissions.link.name.${
      | "owner"
      | "role"
      | "memberDefault"
      | "shareOf"
      | "folderOf"
      | "documentShare"
      | "listedOf"
      | "documentListed"
      | "botOf"
      | "documentBot"
      | "grant"
      | "grantOther"
      | "automatic"
      | "unreadable"
      | "untitled"}`
  | `permissions.link.role.${"owner" | "admin" | "member" | "worker" | "botOwner"}`
  | `permissions.link.document.${"pageOnly" | "unlisted" | "othersThan"}`
  | `permissions.rules.${"whole" | "more" | "anything"}`;

export interface RoleLinkOf {
  principal: string;
  role: string;
  resource: string;
}

export interface NamedRule {
  name: string;
  // What wrote the rule; empty on a rule a person wrote.
  managedBy?: string;
  link?: RoleLinkOf;
  // The text of a permit or guardrail, where the list answers it.
  text?: string;
  // The one thing the text is on.
  resource?: string;
  choices?: Choices;
  documentRule?: {
    kind: string;
    principals: readonly string[];
    actions: readonly string[];
  };
}

export interface Named {
  t: (word: NamingWord, values?: Record<string, string>) => string;
  // The word of an action, as `iam:document.read`, where one is written.
  action: (id: string) => string | undefined;
  // A person, a former member included (garam ADR-0420).
  person: (grn: string) => string;
  // A bot, team, project, organization or app, where one is known.
  thing: (grn: string) => string | undefined;
  app: (slug: string) => string;
  // A document's title, where the caller may read the document.
  title: (grn: string) => string | undefined;
  // Whether that document is a folder (ADR-0439).
  folder: (grn: string) => boolean;
  // What a rule's choices are said in: what the rules name, no more.
  names: EditorNames | undefined;
}

// The type and identifier of the resource a GRN names, the last pair of it.
export function grnOf(grn: string): { type: string; id: string } {
  const parts = grn.split("#")[0].split("/");
  return { type: parts.at(-2) ?? "", id: parts.at(-1) ?? "" };
}

export const isPersonGrn = (grn: string) => grnOf(grn).type === "user";

const ROLE_WORDS: Record<string, NamingWord> = {
  owner: "permissions.link.role.owner",
  admin: "permissions.link.role.admin",
  member: "permissions.link.role.member",
  worker: "permissions.link.role.worker",
};

// What the platform calls the rules it writes on a document, by how each
// begins (ADR-0373), and what the screen calls them: of one document, and
// where the list does not say which. A share of a page alone is a share.
const DOCUMENT_WORDS: [string, NamingWord, NamingWord][] = [
  ...["document share ", "document page "].map(
    (stored): [string, NamingWord, NamingWord] => [
      stored,
      "permissions.link.name.shareOf",
      "permissions.link.name.documentShare",
    ],
  ),
  [
    "document listed only",
    "permissions.link.name.listedOf",
    "permissions.link.name.documentListed",
  ],
  [
    "document bot home",
    "permissions.link.name.botOf",
    "permissions.link.name.documentBot",
  ],
];

// The rule every member's documents start from.
const MEMBER_DEFAULT = "document default ";

// A grant of an install is stored as `<app slug> <action>`.
const GRANT = /^(\S+) ([a-z-]+:\S+)$/;

// The things a rule's text names, and the actions it names.
const TEXT_GRN = /"(grn:[^"\\]+)"/g;
const TEXT_ACTION = /\b(\w+)::Action::"([^"\\]+)"/g;

export const grnsIn = (text: string) =>
  [...text.matchAll(TEXT_GRN)].map(([, grn]) => grn);

const nameOf = (grn: string, { person, thing }: Named) =>
  isPersonGrn(grn) ? person(grn) : (thing(grn) ?? grnOf(grn).id);

// The one document a rule is on, where the list says it.
export const documentOf = (rule: NamedRule) =>
  rule.resource && grnOf(rule.resource).type === "document"
    ? rule.resource
    : undefined;

// A document as a rule's name says it.
function documentWord(grn: string, { title, t }: Named) {
  const known = title(grn);
  if (known === undefined) return t("permissions.link.name.unreadable");
  return known === "" ? t("permissions.link.name.untitled") : `'${known}'`;
}

/**
 * A rule a person wrote keeps its name. One the platform wrote is named
 * for what it does: its stored name is the platform's own and is never
 * shown, one not known here included.
 */
export function ruleName(rule: NamedRule, named: Named): string {
  const { t } = named;
  if (!rule.managedBy) return rule.name;
  const { link } = rule;
  if (link) {
    return link.role === "owner" && grnOf(link.resource).type === "bot"
      ? t("permissions.link.name.owner", {
          name: nameOf(link.resource, named),
        })
      : t("permissions.link.name.role", {
          name: nameOf(link.principal, named),
        });
  }
  if (rule.managedBy === "documents") {
    if (rule.name.startsWith(MEMBER_DEFAULT)) {
      return t("permissions.link.name.memberDefault");
    }
    const known = DOCUMENT_WORDS.find(([stored]) =>
      rule.name.startsWith(stored),
    );
    if (known) {
      const [, of, any] = known;
      const document = documentOf(rule);
      if (!document) return t(any);
      const word =
        of === "permissions.link.name.shareOf" && named.folder(document)
          ? "permissions.link.name.folderOf"
          : of;
      return t(word, { title: documentWord(document, named) });
    }
  }
  const grant =
    rule.managedBy === "clusters" ? GRANT.exec(rule.name) : undefined;
  if (grant) {
    const program = named.app(grant[1]);
    const action = named.action(grant[2]);
    return action
      ? t("permissions.link.name.grant", { program, action })
      : t("permissions.link.name.grantOther", { program });
  }
  return t("permissions.link.name.automatic");
}

function roleSays(link: RoleLinkOf, named: Named): RuleSays {
  const { t, names } = named;
  const owned = link.role === "owner" && grnOf(link.resource).type === "bot";
  const resource = nameOf(link.resource, named);
  const word = owned
    ? t("permissions.link.role.botOwner")
    : Object.hasOwn(ROLE_WORDS, link.role)
      ? t(ROLE_WORDS[link.role])
      : link.role;
  return {
    kind: "role",
    subject: nameOf(link.principal, named),
    role: word,
    over:
      link.resource === names?.org.grn
        ? t("permissions.rules.whole", { name: resource })
        : resource,
  };
}

// What a sharing setting's rule covers, for one choices cannot say
// (ADR-0464). A kind or an action not known here is left to be said as a
// rule written as code, rather than half said.
function documentSays(rule: NamedRule, named: Named): RuleSays | undefined {
  const { t } = named;
  const covered = rule.documentRule;
  const document = documentOf(rule);
  if (!covered || !document) return undefined;
  const words = covered.actions.flatMap(
    (action) => named.action(`iam:${action}`) ?? [],
  );
  if (words.length === 0 || words.length < covered.actions.length) {
    return undefined;
  }
  const names = covered.principals.map((grn) => nameOf(grn, named)).join(", ");
  const title = named.title(document);
  const whole = title || documentWord(document, named);
  const every = t("permissions.rules.anything");
  switch (covered.kind) {
    case "page-share":
      return {
        kind: "role",
        subject: names,
        role:
          words.length <= 2
            ? words.join(", ")
            : t("permissions.rules.more", {
                first: words[0],
                count: String(words.length - 1),
              }),
        over: t("permissions.link.document.pageOnly", {
          title: documentWord(document, named),
        }),
      };
    case "listed-only":
      return {
        kind: "role",
        subject: t("permissions.link.document.unlisted"),
        role: every,
        over: whole,
      };
    case "bot-home":
      return {
        kind: "role",
        subject: t("permissions.link.document.othersThan", { names }),
        role: every,
        over: whole,
      };
    default:
      return undefined;
  }
}

/** What a rule's text names, for a text the choices cannot say. */
function textTerms(rule: NamedRule, named: Named): string[] {
  const document = documentOf(rule);
  const things = [
    ...(document ? [named.title(document)] : []),
    ...grnsIn(rule.text ?? "").map((grn) =>
      isPersonGrn(grn) ? named.person(grn) : named.thing(grn),
    ),
  ];
  const actions = [...(rule.text ?? "").matchAll(TEXT_ACTION)].map(
    ([, namespace, id]) => named.action(`${namespace.toLowerCase()}:${id}`),
  );
  return [...new Set([...things, ...actions])].filter(
    (term): term is string => !!term,
  );
}

// A share is written over what is within a document or to what is within
// a team; a list's cell says the document or the team by name alone.
function byName(target: Target): Target {
  const { within, kind } = target;
  return within &&
    !kind &&
    (within.type === "Iam::Document" || within.type === "Iam::Team")
    ? { entity: within }
    : target;
}

/**
 * Who a rule is about, what they may do and over what. A rule the list
 * gives neither choices nor a text for is said as one written as code,
 * since blank columns would not say what kind of rule it is.
 */
export function ruleSays(rule: NamedRule, named: Named): RuleSays {
  if (rule.link) return roleSays(rule.link, named);
  if (rule.choices) {
    const { who, where } = rule.choices;
    return {
      kind: "choices",
      choices: {
        ...rule.choices,
        who: who.map(byName),
        where: where.map(byName),
      },
    };
  }
  return (
    documentSays(rule, named) ?? {
      kind: "code",
      terms: textTerms(rule, named),
    }
  );
}
