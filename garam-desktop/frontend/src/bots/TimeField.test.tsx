import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, expect, test } from "vitest";

import { TimeField } from "./TimeField";

afterEach(cleanup);

function Held() {
  const [at, setAt] = useState("09:00");
  return <TimeField aria-label="At" value={at} change={setAt} />;
}

const field = () => screen.getByLabelText("At") as HTMLInputElement;

test.each([
  ["1308", "13:08"],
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
