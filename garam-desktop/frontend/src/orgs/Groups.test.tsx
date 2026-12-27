import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Groups } from "./Groups";
import { Kind, type NewGroup } from "../core/hub";
import { stubHub } from "../testing/stubHub";
import { stubOrganization } from "../testing/stubOrganization";
import { stubRegisteredBots } from "../testing/stubRegisteredBots";

afterEach(cleanup);

const PEOPLE = [
  {
    id: "owner",
    kind: Kind.KindPerson,
    name: "Sam",
    role: "",
    look: "",
  },
  { id: "ada", kind: Kind.KindBot, name: "Ada", role: "", look: "" },
  { id: "bo", kind: Kind.KindBot, name: "Bo", role: "", look: "" },
];

test("lists each group's name, lead and members by name alone", async () => {
  render(
    <Groups
      core={{
        ...stubHub,
        ...stubOrganization,
        ...stubRegisteredBots,
        participants: async () => PEOPLE,
        groups: async () => [
          { id: "crew", name: "Crew", lead: "ada", members: ["ada", "owner"] },
          { id: "solo", name: "Solo", lead: "bo", members: null },
        ],
      }}
    />,
  );

  const list = await screen.findByRole("list", { name: "Groups" });
  await within(list).findByText("Lead: Ada");
  expect([...list.children].map((row) => row.textContent)).toEqual([
    "CrewLead: AdaMembers: Ada, Sam",
    "SoloLead: BoMembers: ",
  ]);
  expect(list.textContent).not.toMatch(/\b(bot|person)\b/i);
});

test("creates a group with its lead and members", async () => {
  const createGroup = vi.fn(async (group: NewGroup) => ({
    id: "crew",
    ...group,
  }));
  render(
    <Groups
      core={{ ...stubHub, participants: async () => PEOPLE, createGroup }}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "New group" }));
  const form = await screen.findByRole("form", { name: "New group" });
  fireEvent.change(within(form).getByRole("textbox", { name: "Name" }), {
    target: { value: "Crew" },
  });
  fireEvent.change(within(form).getByRole("combobox", { name: /^Lead/ }), {
    target: { value: "ada" },
  });
  fireEvent.click(within(form).getByRole("checkbox", { name: "Bo" }));
  fireEvent.click(within(form).getByRole("button", { name: "Create group" }));

  await vi.waitFor(() =>
    expect(createGroup).toHaveBeenCalledWith({
      name: "Crew",
      lead: "ada",
      members: ["bo"],
    }),
  );
});
