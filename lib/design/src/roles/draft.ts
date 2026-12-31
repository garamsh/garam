import { type Locale, type RoleKey, roleOf } from "./catalog";

// What a person has written and selected on the form. A field absent is
// one they left alone, which holds what the role chosen says.
export interface RoleDraft {
  role?: RoleKey;
  name?: string;
  instructions?: string;
  // Selected by the person, by the app's own identifiers.
  connectors: string[];
  skills: string[];
  automation: boolean;
}

export const EMPTY_DRAFT: RoleDraft = {
  connectors: [],
  skills: [],
  automation: false,
};

// Choosing a role refills what the person left alone. The first
// automation is another one of another role, so its selection goes.
export const chooseRole = (draft: RoleDraft, role: RoleKey): RoleDraft =>
  role === draft.role ? draft : { ...draft, role, automation: false };

export const nameOf = (draft: RoleDraft, locale: Locale): string =>
  draft.name ?? roleOf(draft.role)?.botName?.[locale] ?? "";

export const instructionsOf = (draft: RoleDraft, locale: Locale): string =>
  draft.instructions ?? roleOf(draft.role)?.instructions?.[locale] ?? "";
