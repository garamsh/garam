import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { TimeField } from "../time-field";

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

test("keeps to the 24-hour clock where the region's has 12 hours", () => {
  vi.spyOn(window.navigator, "language", "get").mockReturnValue("en-US");
  const { container } = render(<Held />);

  fireEvent.change(field(), { target: { value: "13:30" } });

  expect(field().value).toBe("13:30");
  expect(container.textContent).toBe("");
});
