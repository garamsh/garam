import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { TimeField } from "./TimeField";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function Held() {
  const [at, setAt] = useState("09:00");
  return <TimeField aria-label="At" value={at} change={setAt} />;
}

const field = () => screen.getByLabelText("At") as HTMLInputElement;

test.each([
  ["1308", "13:08"],
  ["13:08", "13:08"],
  ["1:30", "01:30"],
  ["9:05", "09:05"],
  ["830", "08:30"],
  ["2545", "02:54"],
  ["1275", "12:5"],
])("takes %s typed over a time as %s", async (typed, shown) => {
  render(<Held />);

  await userEvent.type(field(), typed);

  expect(field().value).toBe(shown);
});

test("fills the minutes nothing was typed for on leaving", () => {
  render(<Held />);

  fireEvent.change(field(), { target: { value: "7" } });
  fireEvent.blur(field());

  expect(field().value).toBe("07:00");
});

test("ends the hour at a colon typed after one digit", async () => {
  render(<Held />);

  await userEvent.type(field(), "1:");

  expect(field().value).toBe("01:");
});

test("fills a lone minute from the front on leaving", async () => {
  render(<Held />);

  await userEvent.type(field(), "1:5");
  await userEvent.tab();

  expect(field().value).toBe("01:05");
});

test("takes a colon back and another time typed", async () => {
  render(<Held />);

  await userEvent.type(field(), "1:");
  await userEvent.keyboard("{Backspace}{Backspace}{Backspace}");
  expect(field().value).toBe("");
  await userEvent.keyboard("21:45");

  expect(field().value).toBe("21:45");
});

test("writes the time on a 12-hour clock beside the field", () => {
  vi.spyOn(window.navigator, "language", "get").mockReturnValue("en-US");
  render(<Held />);

  fireEvent.change(field(), { target: { value: "1:30" } });

  expect(screen.getByText("1:30 AM")).toBeTruthy();
  expect(field().getAttribute("aria-describedby")).toBe(
    screen.getByText("1:30 AM").id,
  );
});

test("adds nothing beside the field on a 24-hour clock", () => {
  vi.spyOn(window.navigator, "language", "get").mockReturnValue("en-GB");
  const { container } = render(<Held />);

  expect(container.textContent).toBe("");
  expect(field().getAttribute("aria-describedby")).toBeNull();
});
