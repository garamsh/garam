import { useState } from "react";

import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test } from "vitest";

import { forgetHanded, useHanded } from "@garam/design/hooks/use-handed";
import { forgetHeld, HeldFor, useHeld } from "@garam/design/hooks/use-held";

import { usePlaces, useReturnable } from "./places";

afterEach(() => {
  cleanup();
  forgetHeld();
  forgetHanded();
});

interface Props {
  account?: string;
  paused?: boolean;
  leave?: (act: () => void) => void;
}

const now = (act: () => void) => act();

let side: ((by: -1 | 1) => void) | undefined;
const buttons = (walk: (by: -1 | 1) => void) => {
  side = walk;
  return () => {};
};

// A window of two screens, each keeping what it shows as the app's do.
function Window({ account = "a", paused = false, leave = now }: Props) {
  const [view, setView] = useHanded("app.view", "bots");
  const [bot, setBot] = useHanded("app.bot", "");
  const [section, setSection] = useHanded("app.section", "profile");
  // A filter, which no history holds.
  const [filter, setFilter] = useHanded("inbox.others", "");
  const [product, setProduct] = useHeld(
    { org: "", screen: "store", id: "open" },
    "",
  );
  const [panel, setPanel] = useState("closed");
  useReturnable("automations.open", panel, setPanel);
  const [dialog, setDialog] = useState(false);
  const moved = usePlaces({
    account,
    paused,
    leave,
    going: () => {},
    buttons,
  });
  const press = (name: string, run: () => void) => (
    <button onClick={run}>{name}</button>
  );
  return (
    <>
      <p data-testid="shown">
        {[view, bot, section, product, panel].join("|")}
      </p>
      {press("store", () => setView("store"))}
      {press("settings", () => setView("settings"))}
      {press("mira", () => setBot("mira"))}
      {press("game", () => setProduct("game"))}
      {press("ai", () => setSection("ai"))}
      {press("panel", () => setPanel("open"))}
      {press("ask", () => setDialog(true))}
      {press("told", () => {
        setTimeout(() => {
          moved();
          setView("store");
        });
      })}
      <input
        aria-label="filter"
        value={filter}
        onChange={(e) => setFilter(e.target.value)}
      />
      {dialog && <div role="dialog" data-state="open" />}
      <div data-testid="box">{view}</div>
    </>
  );
}

const shown = () => screen.getByTestId("shown").textContent;
// The history reads the page a tick after it changes.
const settled = () => act(() => new Promise((done) => setTimeout(done, 10)));

async function open(props: Props = {}) {
  const user = userEvent.setup();
  const page = render(
    <HeldFor account="a">
      <Window {...props} />
    </HeldFor>,
  );
  await settled();
  const press = async (name: string) => {
    await user.click(screen.getByRole("button", { name }));
    await settled();
  };
  const walk = async (key: "ArrowLeft" | "ArrowRight") => {
    fireEvent.keyDown(document.body, { key, altKey: true });
    await settled();
  };
  return {
    user,
    page,
    press,
    back: () => walk("ArrowLeft"),
    forward: () => walk("ArrowRight"),
  };
}

test("goes back and forward through the screens, what is open with them", async () => {
  const { press, back, forward } = await open();
  await press("mira");
  await press("settings");
  await press("ai");
  await press("panel");

  await back();
  expect(shown()).toBe("settings|mira|ai||closed");
  await back();
  expect(shown()).toBe("settings|mira|profile||closed");
  await back();
  expect(shown()).toBe("bots|mira|profile||closed");
  await back();
  expect(shown()).toBe("bots||profile||closed");
  await back();
  expect(shown()).toBe("bots||profile||closed");

  await forward();
  await forward();
  expect(shown()).toBe("settings|mira|profile||closed");
});

test("walks by the side buttons of a mouse", async () => {
  const { press } = await open();
  await press("store");
  await press("game");

  fireEvent.mouseUp(document.body, { button: 3 });
  await settled();
  expect(shown()).toBe("store||profile||closed");

  fireEvent.mouseUp(document.body, { button: 4 });
  await settled();
  expect(shown()).toBe("store||profile|game|closed");
});

test("walks by the side buttons the app tells of", async () => {
  const { press } = await open();
  await press("settings");

  act(() => side!(-1));
  await settled();
  expect(shown()).toBe("bots||profile||closed");
  act(() => side!(1));
  await settled();
  expect(shown()).toBe("settings||profile||closed");
});

test("keeps no filter, and no change the person did not make", async () => {
  const { user, press, back } = await open();
  await press("settings");
  await user.type(screen.getByLabelText("filter"), "abc");
  // A change no touch made, as something read late makes one.
  fireEvent.click(screen.getByRole("button", { name: "ai" }));
  await settled();

  await back();
  expect(shown()).toBe("bots||ai||closed");
  expect(screen.getByLabelText<HTMLInputElement>("filter").value).toBe("abc");
});

test("keeps a move something else than a touch made", async () => {
  const { back } = await open();
  // No touch on the page, as a clicked notification makes none.
  fireEvent.click(screen.getByRole("button", { name: "told" }));
  await settled();
  expect(shown()).toBe("store||profile||closed");

  await back();
  expect(shown()).toBe("bots||profile||closed");
});

test("stays where a dialog is open, the history is paused, or leaving is held", async () => {
  const held = await open();
  await held.press("settings");
  await held.press("ask");
  await held.back();
  expect(shown()).toBe("settings||profile||closed");
  cleanup();
  forgetHanded();

  let kept: (() => void) | undefined;
  const asked = await open({ leave: (act) => (kept = act) });
  await asked.press("settings");
  await asked.back();
  expect(shown()).toBe("settings||profile||closed");
  act(() => kept!());
  await settled();
  expect(shown()).toBe("bots||profile||closed");
});

test("starts over for another account", async () => {
  const { page, press, back } = await open();
  await press("settings");

  page.rerender(
    <HeldFor account="a">
      <Window account="b" />
    </HeldFor>,
  );
  await settled();
  await back();

  expect(shown()).toBe("settings||profile||closed");
});

test("scrolls a box back to where it was left", async () => {
  const { press, back } = await open();
  const box = screen.getByTestId("box");
  Object.defineProperty(box, "scrollTop", { value: 120, writable: true });
  fireEvent.scroll(box);
  await press("settings");
  box.scrollTop = 0;

  await back();

  await waitFor(() => expect(box.scrollTop).toBe(120));
});
