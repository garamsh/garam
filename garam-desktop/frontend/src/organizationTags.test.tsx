import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { OrganizationChips, tagNames } from "./organizationTags";

afterEach(cleanup);

test("an item shows the names of the organizations it is of", () => {
  const tags = new Map([["m1", ["o1", "o2"]]]);

  expect(tagNames(tags, "m1", new Map([["o1", "Acme"]]))).toEqual(["Acme"]);
  expect(tagNames(tags, "m2", new Map([["o1", "Acme"]]))).toEqual([]);
});

test("each organization is a chip", () => {
  render(<OrganizationChips names={["Acme", "Beta"]} />);

  expect(screen.getByText("Acme")).toBeTruthy();
  expect(screen.getByText("Beta")).toBeTruthy();
});
