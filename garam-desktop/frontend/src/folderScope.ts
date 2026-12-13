import type { DocumentFolder, FolderRule } from "./hub";
import { OWNER } from "./hub";

// Who a folder is shared with besides the owner, by id: the ones a rule
// names at the folder or at any folder above it (ADR-0270). A rule holds
// for what is in the folder, so a folder shows its parents' too.
export function folderScopes(
  folders: readonly DocumentFolder[],
  top: readonly FolderRule[],
): ReadonlyMap<string, readonly string[]> {
  const scopes = new Map<string, readonly string[]>();
  const children = new Map<string, DocumentFolder[]>();
  for (const folder of folders) {
    children.set(folder.parent, [
      ...(children.get(folder.parent) ?? []),
      folder,
    ]);
  }
  const walk = (parent: string, above: ReadonlySet<string>) => {
    for (const folder of children.get(parent) ?? []) {
      const here = new Set(above);
      for (const rule of folder.rules ?? []) {
        if (rule.participant !== OWNER) here.add(rule.participant);
      }
      scopes.set(folder.id, [...here]);
      walk(folder.id, here);
    }
  };
  walk(
    "",
    new Set(top.map((rule) => rule.participant).filter((one) => one !== OWNER)),
  );
  return scopes;
}
