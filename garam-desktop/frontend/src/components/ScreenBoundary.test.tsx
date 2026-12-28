import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { ScreenBoundary } from "./ScreenBoundary";
import { Shell } from "../menu/Shell";

const { emit } = vi.hoisted(() => ({ emit: vi.fn(async () => false) }));
vi.mock("@wailsio/runtime", async (original) => ({
  ...(await original<object>()),
  Events: { Emit: emit },
}));

afterEach(cleanup);
afterEach(() => vi.restoreAllMocks());

let broken = true;
function Screen() {
  if (broken) throw new RangeError("token=s3cret");
  return <p>the screen</p>;
}

const shell = (at: string, content: React.ReactNode) => (
  <Shell column={<p>the menu</p>} nests={false} held={{ org: "", screen: at }}>
    {content}
  </Shell>
);

test("a screen that fails to draw leaves the menu and opens again", () => {
  broken = true;
  vi.spyOn(console, "error").mockImplementation(() => {});
  render(shell("chat", <Screen />));

  expect(screen.getByText("the menu")).toBeTruthy();
  expect(screen.getByRole("alert").textContent).toContain(
    "This screen can’t be shown.",
  );
  expect(emit.mock.calls).toEqual([
    ["screen:fault", { screen: "chat", kind: "RangeError" }],
  ]);

  broken = false;
  fireEvent.click(screen.getByRole("button", { name: "Open again" }));
  expect(screen.getByText("the screen")).toBeTruthy();
});

test("going to another screen clears the fault", () => {
  broken = true;
  vi.spyOn(console, "error").mockImplementation(() => {});
  const shown = render(
    <ScreenBoundary screen="chat">
      <Screen />
    </ScreenBoundary>,
  );
  expect(screen.getByRole("alert")).toBeTruthy();

  shown.rerender(
    <ScreenBoundary screen="inbox">
      <p>the inbox</p>
    </ScreenBoundary>,
  );

  expect(screen.getByText("the inbox")).toBeTruthy();
});
