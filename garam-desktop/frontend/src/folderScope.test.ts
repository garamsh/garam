import { expect, test } from "vitest";

import { folderScopes } from "./folderScope";
import { type DocumentFolder, DocumentLevel, OWNER } from "./hub";

const folder = (
  id: string,
  parent: string,
  who: string[] = [],
): DocumentFolder => ({
  id,
  name: id,
  parent,
  creator: "owner",
  createdAt: "",
  rules: who.map((participant) => ({
    folder: id,
    participant,
    level: DocumentLevel.LevelEdit,
  })),
});

test("a folder with no rule but the owner's is shared with no one", () => {
  const scopes = folderScopes([folder("a", "", [OWNER])], []);

  expect(scopes.get("a")).toEqual([]);
});

test("a folder is shared with the ones its rules and its parents' name", () => {
  const scopes = folderScopes(
    [
      folder("a", "", ["ada"]),
      folder("b", "a", ["bo", "ada"]),
      folder("c", "b"),
    ],
    [{ folder: "", participant: "cy", level: DocumentLevel.LevelEdit }],
  );

  expect(scopes.get("a")).toEqual(["cy", "ada"]);
  expect([...(scopes.get("b") ?? [])].sort()).toEqual(["ada", "bo", "cy"]);
  expect([...(scopes.get("c") ?? [])].sort()).toEqual(["ada", "bo", "cy"]);
});
