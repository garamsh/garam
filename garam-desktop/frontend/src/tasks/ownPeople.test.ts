import { expect, test } from "vitest";

import type { Person } from "../core/coworkCore";

import { ownPeople } from "./ownPeople";

const own = {
  people: async (): Promise<Person[]> => [
    { id: "owner", name: "tester", bot: false, you: true },
    { id: "b", name: "Helper", bot: true, you: false },
  ],
};
const names = async (ownName: () => Promise<string>) =>
  (await ownPeople(own, { ownName: ownName as never })).map((one) => one.name);

test("names the person as they are signed in, and no one else", async () => {
  expect(await names(async () => "Jimin")).toEqual(["Jimin", "Helper"]);
});

test("keeps this PC's name where nobody is signed in", async () => {
  expect(await names(async () => "")).toEqual(["tester", "Helper"]);
  expect(
    await names(async () => {
      throw new Error("no core");
    }),
  ).toEqual(["tester", "Helper"]);
});
