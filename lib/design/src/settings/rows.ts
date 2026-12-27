import type { FindRow } from "./menu";
import type { SettingsKey } from "./sections";
import type { Word } from "./words";

// Every row looking through the settings can lead to: the screen it is
// on and what it is called. The row's id is its `data-setting`.
const ROWS = {
  name: ["profile", "prefs.name"],
  organizations: ["profile", "prefs.organizations"],
  "sign-out": ["profile", "prefs.signOut"],
  "delete-account": ["profile", "prefs.deleteAccount"],
  disconnect: ["profile", "prefs.disconnect"],
  chats: ["notifications", "prefs.notifyChats"],
  faults: ["notifications", "prefs.notifyFaults"],
  theme: ["look", "prefs.theme"],
  language: ["look", "prefs.language"],
  services: ["connectors", "prefs.services"],
  secrets: ["connectors", "prefs.secrets"],
  updates: ["computer", "prefs.updates"],
  daemon: ["computer", "prefs.daemon"],
  developer: ["computer", "prefs.developer"],
  workspace: ["computer", "prefs.workspace"],
  "stop-switch": ["computer", "prefs.stopSwitch"],
  automations: ["computer", "prefs.automations"],
  limits: ["computer", "prefs.limits"],
  groups: ["computer", "prefs.groups"],
  "organization-name": ["general", "prefs.organizationName"],
  address: ["general", "prefs.address"],
  errands: ["general", "prefs.errands"],
  "leave-organization": ["general", "prefs.leaveOrganization"],
  "may-do": ["permissions", "prefs.mayDo"],
  rules: ["permissions", "prefs.rules"],
  "audit-log": ["access", "prefs.auditLog"],
} as const satisfies Record<string, readonly [SettingsKey, Word]>;

export type SettingsRowId = keyof typeof ROWS;

// The rows to look through: those the app draws now, so none leads to a
// row that is not there.
export function findRows(
  t: (word: Word) => string,
  drawn: (row: SettingsRowId) => boolean,
): FindRow[] {
  return (Object.keys(ROWS) as SettingsRowId[]).filter(drawn).map((row) => {
    const [screen, word] = ROWS[row];
    return { screen, row, label: t(word) };
  });
}
