// Decides which properties of a pair differ.

// Sizes and distances pass within this many pixels.
const NEAR = 2;
// Two colours a channel apart by one are the same colour rounded twice.
const ROUNDING = 1;

const round = (n) => Math.round(n * 10) / 10;

/** A value as the report writes it. */
export function show(value) {
  if (value === null) return "none";
  if (Array.isArray(value)) {
    const all = value.map(round);
    return all.every((v) => v === all[0]) ? `${all[0]}` : all.join(" ");
  }
  return typeof value === "number" ? `${round(value)}` : value;
}

const signed = (n) => `${n > 0 ? "+" : ""}${round(n)}`;

const channels = (hex) =>
  [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));

// Answers how far apart two values are, or null where they pass.
function apart(design, screen, allowed) {
  if (typeof design === "number" && typeof screen === "number") {
    // Layout answers fractions, so a hair past the limit is the limit.
    const by = screen - design;
    return Math.abs(by) > allowed + 0.05 ? signed(by) : null;
  }
  if (Array.isArray(design)) {
    const by = screen.map((v, i) => v - design[i]);
    return by.some((v) => Math.abs(v) > allowed + 0.05)
      ? show(by).replace(/(^| )(?=[1-9]|0\.)/g, "$1+")
      : null;
  }
  return design === screen ? null : "differs";
}

function colorApart(design, screen) {
  if (design === null || screen === null) return null;
  const to = channels(screen);
  return channels(design).some((v, i) => Math.abs(v - to[i]) > ROUNDING)
    ? "differs"
    : null;
}

// The space between an element and the pair before it, along the axis
// the design puts them apart on.
function between(before, after, axis) {
  return axis === "vertical"
    ? after.y - (before.y + before.height)
    : after.x - (before.x + before.width);
}

function axisOf(before, after) {
  if (between(before, after, "vertical") > -1) return "vertical";
  if (between(before, after, "horizontal") > -1) return "horizontal";
  return null;
}

const asWritten = (value) => [value];
const unscaled = { fontSizes: asWritten, spacings: asWritten };

// The smallest distance from a screen's value to one that is right.
const nearest = (right, value) =>
  right.reduce((a, b) => (Math.abs(value - b) < Math.abs(value - a) ? b : a));

// The design's value as the report writes it, beside the steps that
// stand for it where it is off the scale.
function scaled(value, right) {
  const given = Array.isArray(value) ? value : [value];
  const off = given.some((v, i) => right[i].length > 1 || right[i][0] !== v);
  if (!off) return show(value);
  const steps = right.map((r) => r.map(show).join(" or "));
  const same = steps.every((s) => s === steps[0]);
  return `${show(value)} (scale: ${same ? steps[0] : steps.join(", ")})`;
}

/**
 * Compares a pair's two readings. before holds the previous pair's
 * readings, or null. Each row's kind is "fail", "intended" for a
 * property the list declares, or "text" for a width the two texts set.
 */
export function diff(design, screen, before, differs = {}, scale = unscaled) {
  const rows = [];
  const add = (property, a, b, by, label = property) => {
    if (by === null) return;
    const why = differs[property];
    rows.push({
      property: label,
      design: a.written ?? show(a),
      screen: show(b),
      difference: by,
      kind: why ? "intended" : "fail",
      ...(why && { why }),
    });
  };
  const compare = (property, allowed) =>
    add(
      property,
      design[property],
      screen[property],
      apart(design[property], screen[property], allowed),
    );

  compare("x", NEAR);
  compare("y", NEAR);
  if (design.text !== screen.text) {
    if (apart(design.width, screen.width, NEAR) !== null)
      rows.push({
        property: "width",
        design: `${show(design.width)} "${design.text}"`,
        screen: `${show(screen.width)} "${screen.text}"`,
        difference: "text differs",
        kind: "text",
      });
  } else compare("width", NEAR);
  compare("height", NEAR);
  // Sizes and spaces are judged against the step the design's value
  // stands for.
  const stepped = (property, a, b, right, allowed, label) => {
    const lists = [a].flat().map(right);
    const wanted = [b].flat().map((v, i) => nearest(lists[i], v));
    const by = Array.isArray(a)
      ? apart(wanted, b, allowed)
      : apart(wanted[0], b, allowed);
    add(property, { written: scaled(a, lists) }, b, by, label);
  };

  stepped("fontSize", design.fontSize, screen.fontSize, scale.fontSizes, 0);
  compare("fontWeight", 0);
  compare("lineHeight", NEAR);
  for (const property of ["color", "backgroundColor", "borderColor"])
    add(
      property,
      design[property],
      screen[property],
      colorApart(design[property], screen[property]),
    );
  // A line that is there or not shows at one pixel.
  compare("borderWidth", 0);
  compare("borderRadius", NEAR);
  stepped("padding", design.padding, screen.padding, scale.spacings, NEAR);

  const axis = before && axisOf(before.design, design);
  if (axis) {
    const a = between(before.design, design, axis);
    const b = between(before.screen, screen, axis);
    stepped("gap", a, b, scale.spacings, NEAR, `gap (${axis})`);
  }
  return rows;
}
