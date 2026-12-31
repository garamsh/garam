import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { UpdatesProvider } from "../computer/updates";
import { stubCore } from "../testing/stubCore";
import { Settings } from "./Settings";

afterEach(cleanup);

test("goes to the stop switch's line where another screen leads", async () => {
  Element.prototype.scrollIntoView = () => {};
  const core = stubCore({});
  const reached = vi.fn();
  render(
    <UpdatesProvider core={core}>
      <Settings
        core={core}
        section="automations"
        show={() => {}}
        changed={() => {}}
        finding={false}
        setFinding={() => {}}
        retry={() => {}}
        openPage={() => {}}
        account={{
          signedIn: true,
          person: { id: "grn:user:sam", name: "Sam", orgs: [] },
          signIn: () => {},
          signOut: () => {},
          rename: async () => {},
          openAccount: async () => {},
        }}
        sought="stop-switch"
        reached={reached}
      />
    </UpdatesProvider>,
  );

  await waitFor(() => expect(reached).toHaveBeenCalled());
  expect(document.activeElement?.textContent).toContain("Stop everything");
  expect(screen.getByRole("switch", { name: "Stop everything" })).toBeTruthy();
});
