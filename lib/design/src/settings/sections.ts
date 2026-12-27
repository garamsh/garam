import {
  BellIcon,
  BookOpenIcon,
  BoxIcon,
  ContrastIcon,
  HouseIcon,
  KeyIcon,
  ListIcon,
  type LucideIcon,
  MonitorIcon,
  PlugIcon,
  ShieldCheckIcon,
  SmartphoneIcon,
  UserIcon,
} from "lucide-react";

import type { Word } from "./words";

// The person's own screens, in the menu's order.
export const MINE = [
  "profile",
  "ai",
  "notifications",
  "look",
  "connectors",
  // Only a build that has remote use offers it.
  "devices",
  "computer",
] as const;

// The chosen organization's screens, in the menu's order.
export const ORGANIZATION = [
  "general",
  "products",
  "members",
  "permissions",
  "access",
  "skills",
  "org-connectors",
] as const;

export type MineKey = (typeof MINE)[number];
export type OrganizationKey = (typeof ORGANIZATION)[number];
export type SettingsKey = MineKey | OrganizationKey;

export const SECTION_WORDS: Record<SettingsKey, Word> = {
  profile: "prefs.profile",
  ai: "prefs.ai",
  notifications: "prefs.notifications",
  look: "prefs.look",
  connectors: "prefs.connectors",
  devices: "prefs.devices",
  computer: "prefs.computer",
  general: "prefs.general",
  products: "prefs.products",
  members: "prefs.members",
  permissions: "prefs.permissions",
  access: "prefs.access",
  skills: "prefs.skills",
  "org-connectors": "prefs.connectors",
};

export const SECTION_ICONS: Record<SettingsKey, LucideIcon> = {
  profile: UserIcon,
  ai: KeyIcon,
  notifications: BellIcon,
  look: ContrastIcon,
  connectors: PlugIcon,
  devices: SmartphoneIcon,
  computer: MonitorIcon,
  general: HouseIcon,
  products: BoxIcon,
  members: UserIcon,
  permissions: ShieldCheckIcon,
  access: ListIcon,
  skills: BookOpenIcon,
  "org-connectors": PlugIcon,
};

export const ofOrganization = (key: SettingsKey): key is OrganizationKey =>
  (ORGANIZATION as readonly string[]).includes(key);
