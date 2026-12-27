// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { OrgFilter, OrgUnread } from "./OrgFilter";
import { joinReads } from "../core/orgReads";

afterEach(cleanup);

const org = (id: string, name: string) => ({ id, name, yours: 1 });

test("keeps an organization unread where any list could not read it", () => {
  const read = { org: "a", name: "Acme", state: "read" };
  const slow = { org: "a", name: "Acme", state: "slow" };

  expect(joinReads([read], undefined, [slow], [read])).toEqual([slow]);
});

test("narrows to one of a few organizations by a chip", () => {
  const choose = vi.fn();
  render(
    <OrgFilter
      orgs={[org("a", "Acme"), org("b", "Bolt")]}
      total={2}
      only={undefined}
      choose={choose}
    />,
  );

  fireEvent.click(screen.getByRole("button", { name: "Bolt" }));

  expect(choose).toHaveBeenCalledWith("b");
});

test("folds many organizations into one button", () => {
  render(
    <OrgFilter
      orgs={["a", "b", "c", "d", "e"].map((id) => org(id, `Org ${id}`))}
      total={5}
      only={undefined}
      choose={() => {}}
    />,
  );

  expect(screen.getAllByRole("button")).toHaveLength(1);
});

test("says which organization was not loaded, and tries again", () => {
  const retry = vi.fn();
  render(<OrgUnread name="Acme" retry={retry} />);

  expect(screen.getByRole("status").textContent).toContain(
    "Acme could not be loaded",
  );
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));

  expect(retry).toHaveBeenCalled();
});
