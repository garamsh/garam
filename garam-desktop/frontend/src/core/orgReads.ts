import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";

export type OrgRead = document.OrgRead;

// Whether nothing of the organization is in the list it was read for.
export const unreadOrg = (one: OrgRead) => one.state !== "read";

// How each organization went over the lists shown together: one that
// any of them could not read is unread.
export function joinReads(...lists: (OrgRead[] | undefined)[]): OrgRead[] {
  const joined = new Map<string, OrgRead>();
  for (const one of lists.flatMap((list) => list ?? [])) {
    const was = joined.get(one.org);
    if (!was || unreadOrg(one)) joined.set(one.org, one);
  }
  return [...joined.values()];
}
