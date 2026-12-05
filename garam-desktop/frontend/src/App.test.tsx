import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { App } from "./App";

afterEach(cleanup);

test("lists the Bots the core returns", async () => {
  render(
    <App
      listBots={async () => [
        { name: "arlo", role: "Designer", stopped: false },
        { name: "mira", role: "Game Lead", stopped: false },
      ]}
    />,
  );

  const items = await screen.findAllByRole("listitem");
  expect(items.map((item) => item.textContent)).toEqual(["arlo", "mira"]);
});

test("shows the core's error and no list where the core fails", async () => {
  render(
    <App
      listBots={async () => {
        throw new Error("the daemon serves no release this client speaks");
      }}
    />,
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "the daemon serves no release this client speaks",
  );
  expect(screen.queryByRole("list")).toBeNull();
  expect(screen.getByRole("navigation", { name: "Main" })).toBeDefined();
  expect(screen.getByRole("main")).toBeDefined();
});
