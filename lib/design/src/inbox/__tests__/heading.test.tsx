import { fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { expect, it } from "vitest";

import { InboxTabs, inboxTabId } from "../heading";

function Shown() {
  const [shown, show] = useState<"tasks" | "notices">("tasks");
  return (
    <>
      <InboxTabs
        title="Inbox"
        label="Lists"
        panel="list"
        shown={shown}
        show={show}
        tabs={[
          { key: "tasks", label: "Tasks" },
          { key: "notices", label: "Notifications" },
        ]}
      />
      <div
        id="list"
        role="tabpanel"
        aria-labelledby={inboxTabId("list", shown)}
      >
        rows
      </div>
    </>
  );
}

it("goes to the last and the first list by End and Home, and names the panel", () => {
  render(<Shown />);
  const tabs = screen.getByRole("tablist");

  fireEvent.keyDown(tabs, { key: "End" });

  expect(document.activeElement).toBe(
    screen.getByRole("tab", { name: "Notifications" }),
  );
  expect(screen.getByRole("tabpanel", { name: "Notifications" })).toBeTruthy();

  fireEvent.keyDown(tabs, { key: "Home" });

  expect(screen.getByRole("tabpanel", { name: "Tasks" })).toBeTruthy();
});
