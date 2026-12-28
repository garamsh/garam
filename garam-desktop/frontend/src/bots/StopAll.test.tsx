import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type { HubCore } from "../core/hub";
import { stubHub } from "../testing/stubHub";
import { useStopAll } from "./StopAll";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

function StopAll({ core }: { core: HubCore }) {
  const stop = useStopAll(core);
  return (
    <>
      {stop.control}
      {stop.notices}
    </>
  );
}

const theSwitch = () =>
  screen.getByRole<HTMLButtonElement>("switch", { name: "Stop everything" });

// A core whose switch stands where held says, turned as told.
function coreOf(over: Partial<HubCore> = {}, on = false) {
  const held = { on };
  const core: HubCore = {
    ...stubHub,
    stopSwitch: async () => ({ on: held.on }),
    setStopSwitch: async (next) => {
      held.on = next;
    },
    ...over,
  };
  return { core, held };
}

const read = async () => {
  await vi.waitFor(() => expect(theSwitch().disabled).toBe(false));
  return theSwitch();
};

test("turns the switch and says what it then does", async () => {
  const { core, held } = coreOf();
  render(<StopAll core={core} />);

  const one = await read();
  expect(one.getAttribute("aria-checked")).toBe("false");
  fireEvent.click(one);

  expect(await screen.findByText(/^Everything is stopped\./)).toBeTruthy();
  expect(one.getAttribute("aria-checked")).toBe("true");
  expect(held.on).toBe(true);
});

test("cannot be pressed while what had started is being stopped", async () => {
  let done = () => {};
  const { core } = coreOf({
    setStopSwitch: () => new Promise<void>((resolve) => (done = resolve)),
  });
  render(<StopAll core={core} />);

  const one = await read();
  fireEvent.click(one);

  expect(screen.getByText(/^Stopping the work/)).toBeTruthy();
  expect(one.disabled).toBe(true);
  await act(async () => done());
});

test.each([
  [false, "Couldn’t stop it. no answer"],
  [true, "Couldn’t let it start again. no answer"],
])("keeps to where it stands (%s) when a turn fails", async (on, said) => {
  const { core } = coreOf(
    {
      setStopSwitch: async () => {
        throw new Error("no answer");
      },
    },
    on,
  );
  render(<StopAll core={core} />);

  const one = await read();
  fireEvent.click(one);

  expect(await screen.findByText(said)).toBeTruthy();
  expect(one.getAttribute("aria-checked")).toBe(String(on));
});

test("draws what another window turned it to", async () => {
  vi.useFakeTimers();
  const { core, held } = coreOf();
  render(<StopAll core={core} />);
  await act(() => vi.advanceTimersByTimeAsync(0));

  held.on = true;
  await act(() => vi.advanceTimersByTimeAsync(2_000));

  expect(theSwitch().getAttribute("aria-checked")).toBe("true");
});

test("cannot be turned until its state is read", async () => {
  let fails = true;
  const { core } = coreOf({
    stopSwitch: async () => {
      if (fails) throw new Error("no answer");
      return { on: false };
    },
  });
  render(<StopAll core={core} />);

  expect(
    await screen.findByText("Couldn’t read the state: no answer"),
  ).toBeTruthy();
  expect(theSwitch().disabled).toBe(true);

  fails = false;
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(await read()).toBeTruthy();
});
