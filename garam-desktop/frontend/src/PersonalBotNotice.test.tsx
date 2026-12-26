import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { PersonalBotNotice } from "./PersonalBotNotice";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

test("names the bots garam holds none for and the deleted ones it still holds", async () => {
  render(
    <PersonalBotNotice
      core={{
        personalBotTrouble: async () => ({
          undeclared: ["ada"],
          undeleted: ["old", "older"],
        }),
      }}
      bots={[]}
    />,
  );

  await screen.findByText("garam doesn’t hold these bots yet: ada");
  screen.getByText(/garam still holds these deleted bots: old, older/);
});

test("says nothing where garam's record is whole or cannot be read", async () => {
  const { container, rerender } = render(
    <PersonalBotNotice
      core={{
        personalBotTrouble: async () => ({ undeclared: [], undeleted: [] }),
      }}
      bots={[]}
    />,
  );
  await Promise.resolve();
  expect(container.textContent).toBe("");

  rerender(
    <PersonalBotNotice
      core={{
        personalBotTrouble: async () => {
          throw new Error("garam.sh did not answer");
        },
      }}
      bots={[]}
    />,
  );
  await Promise.resolve();
  expect(container.textContent).toBe("");
});
