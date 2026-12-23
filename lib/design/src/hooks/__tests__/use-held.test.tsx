import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { forgetHeld, HeldFor, useHeld, useHeldScroll } from "../use-held";

afterEach(() => {
  cleanup();
  forgetHeld();
});

function Box({ org = "acme", id }: { org?: string; id?: string }) {
  const [text, setText, drop] = useHeld({ org, screen: "teams", id }, "");
  return (
    <>
      <input value={text} onChange={(e) => setText(e.target.value)} />
      <button onClick={drop}>send</button>
    </>
  );
}

const box = () => screen.getByRole<HTMLInputElement>("textbox");
const write = (value: string) => fireEvent.change(box(), { target: { value } });

const shown = (account: string, org?: string, id?: string) =>
  render(
    <HeldFor account={account}>
      <Box org={org} id={id} />
    </HeldFor>,
  );

test("finds what was written as the screen comes back", () => {
  shown("sam").unmount();
  const first = shown("sam");
  write("half a line");
  first.unmount();
  shown("sam");
  expect(box().value).toBe("half a line");
});

test.each([
  ["another account", "kim", "acme", undefined],
  ["another organization", "sam", "globex", undefined],
  ["another thing on the screen", "sam", "acme", "t-2"],
])("shows none of it to %s", (_, account, org, id) => {
  const first = shown("sam", "acme");
  write("half a line");
  first.unmount();
  shown(account, org, id);
  expect(box().value).toBe("");
});

test("holds nothing of what was sent, or once the person signs out", () => {
  const first = shown("sam");
  write("sent");
  fireEvent.click(screen.getByRole("button", { name: "send" }));
  expect(box().value).toBe("");
  first.unmount();
  const second = shown("sam");
  expect(box().value).toBe("");
  write("unsent");
  second.unmount();
  forgetHeld();
  shown("sam");
  expect(box().value).toBe("");
});

test("holds it only while the screen is up where nobody says whose it is", () => {
  const first = render(<Box />);
  write("loose");
  expect(box().value).toBe("loose");
  first.unmount();
  render(<Box />);
  expect(box().value).toBe("");
});

function List({ rows }: { rows: number }) {
  const ref = useHeldScroll({ org: "acme", screen: "teams" });
  return (
    <ul ref={ref}>
      {Array.from({ length: rows }, (_, i) => (
        <li key={i}>row {i}</li>
      ))}
    </ul>
  );
}

// jsdom lays nothing out: a box scrolls as far as its rows allow.
function scrollable() {
  const tops = new WeakMap<Element, number>();
  Object.defineProperty(HTMLUListElement.prototype, "scrollTop", {
    configurable: true,
    get() {
      return tops.get(this) ?? 0;
    },
    set(to: number) {
      tops.set(this, Math.min(to, this.children.length * 10));
    },
  });
}

const list = (rows: number) => (
  <HeldFor account="sam">
    <List rows={rows} />
  </HeldFor>
);
const ul = () => screen.getByRole("list");
const scrollTo = (top: number) => {
  ul().scrollTop = top;
  fireEvent.scroll(ul());
};

test("scrolls back to where it was left, once the rows are there", async () => {
  scrollable();
  const first = render(list(20));
  scrollTo(150);
  first.unmount();
  const second = render(list(0));
  expect(ul().scrollTop).toBe(0);
  fireEvent.scroll(ul());
  second.rerender(list(20));
  await Promise.resolve();
  expect(ul().scrollTop).toBe(150);
});

test("leaves the box where the person moves it first", async () => {
  scrollable();
  const first = render(list(20));
  scrollTo(150);
  first.unmount();
  const second = render(list(0));
  fireEvent.wheel(ul());
  second.rerender(list(20));
  await Promise.resolve();
  expect(ul().scrollTop).toBe(0);
});
