import { screen } from "@testing-library/react";
import { expect, it } from "vitest";

import { mount } from "../../../testing/cowork";
import { PersonChip } from "../env";

const LEFT = "grn:root/iam/user/u-1234";

it("says a person who is not among every member as one who left", () => {
  mount(<PersonChip id={LEFT} />, { everyMember: true });
  expect(screen.getByText("formerMember")).toBeInTheDocument();
});

it("says nobody left where the members are not all known", () => {
  mount(<PersonChip id={LEFT} />);
  expect(screen.getByText(LEFT)).toBeInTheDocument();
});

it("keeps the ID of a bot nobody knows", () => {
  mount(<PersonChip id="grn:acme/iam/bot/b-1" />, { everyMember: true });
  expect(screen.getByText("grn:acme/iam/bot/b-1")).toBeInTheDocument();
});

const BOT = "grn:acme/iam/bot/b-1";

it("says a bot nobody knows as removed where every bot was read", () => {
  mount(<PersonChip id={BOT} />, { formerBot: "a removed bot" });
  expect(screen.getByText("a removed bot")).toBeInTheDocument();
});

it("names one that is named and never offered", () => {
  mount(<PersonChip id={BOT} />, {
    others: [{ id: BOT, name: "Loa", bot: true }],
    formerBot: "a removed bot",
  });
  expect(screen.getByText("Loa")).toBeInTheDocument();
});
