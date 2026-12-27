import { useMemo } from "react";

import type { OrganizationTag } from "../core/hub";
import { usePolled } from "../lib/usePolled";

// The organizations this PC joined, by id: the names a tag shows.
export type OrganizationNames = ReadonlyMap<string, string>;

// No organization joined, for a screen not given them.
export const NO_ORGANIZATIONS: OrganizationNames = new Map();

// What the organization of each item is, as the bots that handled it
// recorded it (ADR-0270): the organizations of an item by its id. An item
// none handled is absent.
export type Tags = ReadonlyMap<string, readonly string[]>;

// Reads the tags again and again. read must keep its identity between
// renders.
export function useTags(read: () => Promise<OrganizationTag[]>): Tags {
  const { data } = usePolled(read);
  return useMemo(() => {
    const tags = new Map<string, string[]>();
    for (const tag of data ?? []) {
      tags.set(tag.item, [...(tags.get(tag.item) ?? []), tag.organization]);
    }
    return tags;
  }, [data]);
}

// The names of the organizations of an item that this PC joined. One it
// left has no name to show and is not shown.
export function tagNames(
  tags: Tags,
  item: string,
  names: OrganizationNames,
): string[] {
  return (tags.get(item) ?? []).flatMap((id) => {
    const name = names.get(id);
    return name ? [name] : [];
  });
}

// The organization of an item as a chip for each.
export function OrganizationChips({ names }: { names: readonly string[] }) {
  return names.map((name) => (
    <span
      key={name}
      className="w-fit max-w-full truncate rounded-full bg-primary/10 px-2 text-xs font-semibold text-primary"
    >
      {name}
    </span>
  ));
}
