import type { AuditRecord } from "../core/administration";
import type { useT } from "../i18n";
import type { Word } from "../messages.en";

// The actions the person is asked about by these names elsewhere.
const ACTIONS: Record<string, Word> = {
  "iam:org.update": "permissions.canUpdate",
  "iam:org.invite": "permissions.canInvite",
  "iam:group.create": "permissions.canGroup",
  "iam:policy.create": "permissions.canRule",
  "iam:operator.register": "permissions.canCluster",
  "iam:bot.create": "permissions.canBot",
  "iam:audit.read": "permissions.canAudit",
};

// Any other action is said as what it is on and what is done to it.
const NOUNS: Record<string, Word> = {
  app: "audit.noun.app",
  bot: "audit.noun.bot",
  chat: "audit.noun.chat",
  document: "audit.noun.document",
  event: "audit.noun.event",
  group: "audit.noun.group",
  installation: "audit.noun.installation",
  instance: "audit.noun.instance",
  mail: "audit.noun.mail",
  message: "audit.noun.message",
  operator: "audit.noun.operator",
  org: "audit.noun.org",
  permit: "audit.noun.permit",
  policy: "audit.noun.policy",
  presence: "audit.noun.presence",
  product: "audit.noun.product",
  project: "audit.noun.project",
  work: "audit.noun.work",
};

const VERBS: Record<string, Word> = {
  activate: "audit.verb.activate",
  attach: "audit.verb.attach",
  chat: "audit.verb.chat",
  comment: "audit.verb.comment",
  configure: "audit.verb.configure",
  create: "audit.verb.create",
  delegate: "audit.verb.delegate",
  delete: "audit.verb.delete",
  detach: "audit.verb.detach",
  errand: "audit.verb.errand",
  give: "audit.verb.give",
  host: "audit.verb.host",
  manage: "audit.verb.manage",
  order: "audit.verb.order",
  place: "audit.verb.place",
  post: "audit.verb.post",
  read: "audit.verb.read",
  recover: "audit.verb.recover",
  register: "audit.verb.register",
  reissue: "audit.verb.reissue",
  rename: "audit.verb.rename",
  replace: "audit.verb.replace",
  report: "audit.verb.report",
  send: "audit.verb.send",
  update: "audit.verb.update",
  watch: "audit.verb.watch",
  work: "audit.verb.work",
  write: "audit.verb.write",
};

const OUTCOMES: Record<string, Word> = {
  deny: "audit.outcome.deny",
  created: "audit.outcome.created",
  "version-added": "audit.outcome.versionAdded",
  activated: "audit.outcome.activated",
  "rolled-back": "audit.outcome.rolledBack",
};

function actionWords(t: ReturnType<typeof useT>, action: string) {
  if (ACTIONS[action]) return t(ACTIONS[action]);
  const [, noun, verb] = /^iam:(\w+)\.(\w+)$/.exec(action) ?? [];
  return NOUNS[noun] && VERBS[verb]
    ? t("audit.action", { noun: t(NOUNS[noun]), verb: t(VERBS[verb]) })
    : undefined;
}

// One record in words: what was done, then who and what came of it.
// What the app has no word for is left out, and a record nothing can be
// said of gives no row.
export function auditRow(
  t: ReturnType<typeof useT>,
  record: AuditRecord,
  who?: string,
): { title: string; detail?: string } | undefined {
  const action = actionWords(t, record.action);
  const outcome = OUTCOMES[record.outcome];
  const rest = [who, outcome && t(outcome)].filter(Boolean);
  const title = action ?? rest.shift();
  if (!title) return undefined;
  return {
    title: record.count > 1 ? `${title} ×${record.count}` : title,
    detail: rest.join(", ") || undefined,
  };
}
