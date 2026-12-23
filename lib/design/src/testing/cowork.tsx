import { render, type RenderResult } from "@testing-library/react";
import type { ReactElement } from "react";
import { expect } from "vitest";

import { CoworkProvider, type CoworkEnv } from "../cowork/env/env";
import type { Page } from "../cowork/port/model";

// The words of the screens as the tests read them: each word is its
// own text, and its variables follow it, so a test names what it looks
// for.
export const env: CoworkEnv = {
  t: (word, vars) =>
    vars
      ? `${word} ${Object.entries(vars)
          .map(([k, v]) => `${k}=${v}`)
          .join(" ")}`
      : word,
  lang: "en",
  viewer: "me",
  signedIn: { person: "me", org: "team" },
  people: [
    { id: "me", name: "Me", bot: false },
    { id: "minji", name: "Minji", bot: false },
    { id: "loa", name: "Loa", bot: true },
  ],
  teams: [
    { id: "team-design", name: "Design team", members: ["minji", "loa"] },
  ],
};

export const mount = (ui: ReactElement, over: Partial<CoworkEnv> = {}) =>
  render(
    <CoworkProvider env={{ ...env, ...over } as CoworkEnv}>
      {ui}
    </CoworkProvider>,
  );

let order = 0;
export const makePage = (id: string, over: Partial<Page> = {}): Page => ({
  id,
  version: 1,
  parent: null,
  title: id,
  blocks: [{ id: `${id}-b`, type: "p", text: "", by: "me" }],
  values: {},
  valueBy: {},
  sheet: [],
  view: "list",
  collection: false,
  order: order++,
  by: "me",
  at: Date.now(),
  ...over,
});

export const byId = (...pages: Page[]) =>
  Object.fromEntries(pages.map((p) => [p.id, p]));

// A press must be 44px high with a finger (WCAG 2.5.5): each button,
// link, checkbox and menu trigger under `root` says so in a `touch:`
// class, or its label does for it.
const TOUCH = /\btouch:(?:size|h|min-h)-11\b/;
export function expectTouchSized(root: HTMLElement) {
  const presses = root.querySelectorAll<HTMLElement>(
    "button, a[href], [role=button], [role=treeitem], label:has(input[type=checkbox])",
  );
  const small = [...presses].filter(
    (el) =>
      !TOUCH.test(el.className) &&
      !el.closest("[data-touch-ok]") &&
      !el.closest("[aria-hidden=true]") &&
      !el.hasAttribute("hidden"),
  );
  expect(
    small.map((el) => `${el.tagName} ${el.textContent ?? ""} ${el.className}`),
    "controls without a 44px touch size",
  ).toEqual([]);
}

export type { RenderResult };

// The parts of the bots drawn under `root`, the body of each first.
export const layersIn = (root: HTMLElement) =>
  Array.from(root.querySelectorAll("img"), (one) => one.dataset.layer);
