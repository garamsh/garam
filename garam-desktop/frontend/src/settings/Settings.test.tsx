import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { UpdatesProvider } from "../computer/updates";
import { HelpOpener } from "../lib/help";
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

// Settings as someone who is not signed in has it.
function signedOut(finding: boolean, open: () => void) {
  const core = stubCore({});
  render(
    <HelpOpener.Provider value={open}>
      <UpdatesProvider core={core}>
        <Settings
          core={core}
          section="general"
          show={() => {}}
          changed={() => {}}
          finding={finding}
          setFinding={() => {}}
          account={{
            signedIn: false,
            person: undefined,
            signIn: () => {},
            signOut: () => {},
            rename: async () => {},
            openAccount: async () => {},
          }}
          reached={() => {}}
        />
      </UpdatesProvider>
    </HelpOpener.Provider>,
  );
}

test("opens the top of the help page from under the menu", () => {
  const open = vi.fn();
  signedOut(false, open);

  fireEvent.click(screen.getByRole("button", { name: "Help" }));

  expect(open).toHaveBeenCalledWith();
});

test.each(["help", "contact", "도움말", "문의"])(
  "finds the help page in Settings by %s",
  (query) => {
    Element.prototype.scrollIntoView = () => {};
    vi.stubGlobal(
      "ResizeObserver",
      class {
        observe() {}
        unobserve() {}
        disconnect() {}
      },
    );
    const open = vi.fn();
    signedOut(true, open);

    fireEvent.change(screen.getByRole("combobox"), {
      target: { value: query },
    });
    fireEvent.click(screen.getByRole("option", { name: "Help" }));

    expect(open).toHaveBeenCalledWith();
    vi.unstubAllGlobals();
  },
);
