import type { Translate } from "@/lib/messages";

/** A member's role in an organization, as garam names it. */
export type OrgRole = "owner" | "admin" | "member";

/**
 * How a role is named in a language. It holds no client code, so a
 * server component can call it where `org-role.tsx`, a client module,
 * cannot be called from the server.
 */
export function roleLabel(t: Translate, role: OrgRole): string {
  return t(`shared.role.${role}`);
}
