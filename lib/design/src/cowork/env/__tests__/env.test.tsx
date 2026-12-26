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
