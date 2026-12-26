// Reads the pair list, the file naming what to compare. Everything it
// accepts is checked here, so the rest of the tool trusts the result.
import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";

import { readScale } from "./scale.mjs";

/** The properties a pair can declare as differing on purpose. */
export const PROPERTIES = [
  "x",
  "y",
  "width",
  "height",
  "fontSize",
  "fontWeight",
  "lineHeight",
  "color",
  "backgroundColor",
  "borderColor",
  "borderWidth",
  "borderRadius",
  "padding",
  "gap",
];

function object(value, where, keys) {
  if (!value || typeof value !== "object" || Array.isArray(value))
    throw new Error(`${where} is not an object`);
  const unknown = Object.keys(value).filter((key) => !keys.includes(key));
  if (unknown.length)
    throw new Error(`${where} has no member ${unknown.join(", ")}`);
  return value;
}

function text(value, where) {
  if (typeof value !== "string" || !value)
    throw new Error(`${where} is not a non-empty string`);
  return value;
}

function list(value, where) {
  if (!Array.isArray(value) || !value.length)
    throw new Error(`${where} is not a non-empty array`);
  return value;
}

function whole(value, where, least) {
  if (!Number.isInteger(value) || value < least)
    throw new Error(`${where} is not a whole number from ${least}`);
  return value;
}

// An element: a Playwright selector, or a role and its accessible name.
function target(value, where) {
  if (typeof value === "string") return { selector: text(value, where) };
  const given = object(value, where, ["selector", "role", "name", "nth"]);
  if (!given.selector === !given.role)
    throw new Error(`${where} takes one of selector and role`);
  if (given.selector) text(given.selector, `${where}.selector`);
  else text(given.role, `${where}.role`);
  if (given.name !== undefined) text(given.name, `${where}.name`);
  if (given.nth !== undefined) whole(given.nth, `${where}.nth`, 0);
  return given;
}

function step(value, where) {
  const given = object(value, where, ["click", "waitFor"]);
  const [action, ...more] = Object.keys(given);
  if (!action || more.length)
    throw new Error(`${where} takes one of click and waitFor`);
  return { action, target: target(given[action], `${where}.${action}`) };
}

function pair(value, where) {
  const given = object(value, where, ["name", "design", "screen", "differs"]);
  const differs = object(given.differs ?? {}, `${where}.differs`, PROPERTIES);
  for (const [property, why] of Object.entries(differs))
    text(why, `${where}.differs.${property}`);
  return {
    name: text(given.name, `${where}.name`),
    design: target(given.design, `${where}.design`),
    screen: target(given.screen, `${where}.screen`),
    differs,
  };
}

// Puts environment variables into ${NAME}, so a list kept in a
// repository names no folder of one computer.
function expand(value, where) {
  return text(value, where).replace(/\$\{(\w+)\}/g, (_, name) => {
    if (!process.env[name])
      throw new Error(`${where} names \${${name}}, which is unset`);
    return process.env[name];
  });
}

/** Reads and checks the pair list at path. */
export function readList(path) {
  const given = object(JSON.parse(readFileSync(path, "utf8")), "the list", [
    "design",
    "url",
    "sizes",
    "themes",
    "locale",
    "storage",
    "scale",
    "steps",
    "pairs",
  ]);
  const design = expand(given.design, "design");
  const storage = given.storage ?? {};
  object(storage, "storage", Object.keys(storage));
  for (const [key, value] of Object.entries(storage))
    text(value, `storage.${key}`);
  return {
    // Where a view's design file is: {width}, {height} and {theme} name
    // the view, and a relative path starts at the list's folder.
    design: ({ width, height, theme }) =>
      resolve(
        dirname(path),
        design
          .replaceAll("{width}", width)
          .replaceAll("{height}", height)
          .replaceAll("{theme}", theme),
      ),
    url: expand(given.url, "url"),
    sizes: list(given.sizes, "sizes").map((size, i) => {
      const where = `sizes[${i}]`;
      object(size, where, ["width", "height"]);
      return {
        width: whole(size.width, `${where}.width`, 1),
        height: whole(size.height, `${where}.height`, 1),
      };
    }),
    themes: list(given.themes, "themes").map((theme) => {
      if (theme !== "light" && theme !== "dark")
        throw new Error(`themes takes light and dark, not ${theme}`);
      return theme;
    }),
    locale: given.locale && text(given.locale, "locale"),
    storage,
    scale:
      given.scale === undefined
        ? undefined
        : readScale(resolve(dirname(path), expand(given.scale, "scale"))),
    steps: (given.steps ?? []).map((value, i) => step(value, `steps[${i}]`)),
    pairs: list(given.pairs, "pairs").map((value, i) =>
      pair(value, `pairs[${i}]`),
    ),
  };
}
