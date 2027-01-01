import { cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import type { CoworkCore } from "../core/coworkCore";
import { fakeCowork } from "../testing/stubCowork";
import { useTaskScreenEnv } from "./useTaskScreenEnv";

afterEach(cleanup);

const people = [
  { id: "grn:root/iam/user/sam", name: "Sam", bot: false, you: true },
];

const envOf = (space: string, read: () => Promise<typeof people>) => {
  const cowork = { ...fakeCowork([]), taskPeople: read };
  const core = { coworkSpace: () => cowork } as CoworkCore;
  return renderHook(() =>
    useTaskScreenEnv({
      core,
      space,
      account: people[0].id,
      openLink: () => {},
    }),
  ).result;
};

test("an organization's people are all its members once they are read", async () => {
  const env = envOf("acme", async () => people);
  expect(env.current.everyMember).toBe(false);

  await waitFor(() => expect(env.current.people).toHaveLength(1));
  expect(env.current.everyMember).toBe(true);
});

test("the people of the person's own space are not all there are", async () => {
  const env = envOf("", async () => people);

  await waitFor(() => expect(env.current.people).toHaveLength(1));
  expect(env.current.everyMember).toBe(false);
});
