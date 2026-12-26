// Opens a page and reads what one element looks like as painted.

/** Opens address in a context of the view's size and theme. */
export async function open(browser, address, view, options = {}) {
  const { locale, storage = {} } = options;
  const context = await browser.newContext({
    viewport: { width: view.width, height: view.height },
    deviceScaleFactor: 1,
    colorScheme: view.theme,
    reducedMotion: "reduce",
    ...(locale && { locale }),
  });
  const seeded = Object.entries(storage).map(([key, value]) => [
    key,
    value.replaceAll("{theme}", view.theme),
  ]);
  await context.addInitScript((entries) => {
    for (const [key, value] of entries) localStorage.setItem(key, value);
  }, seeded);
  const page = await context.newPage();
  page.setDefaultTimeout(15_000);
  // A comparison is made at 100% zoom with a 16px default font.
  const session = await context.newCDPSession(page);
  await session.send("Page.setFontSizes", { fontSizes: { standard: 16 } });
  await page.goto(address);
  return page;
}

/** The locator of a list's target on a page. */
export function locate(page, target) {
  const found = target.role
    ? page.getByRole(target.role, {
        ...(target.name && { name: target.name, exact: true }),
      })
    : page.locator(target.selector);
  return target.nth === undefined ? found : found.nth(target.nth);
}

/** Waits for fonts and ends motion, so two readings agree. */
export async function settle(page) {
  await page.addStyleTag({
    content:
      "*,*::before,*::after{transition:none!important;animation:none!important}",
  });
  await page.mouse.move(
    page.viewportSize().width - 1,
    page.viewportSize().height - 1,
  );
  await page.evaluate(() => document.fonts.ready);
}

// Runs in the page. Colours are drawn on a one-pixel canvas over the
// backgrounds behind them, so oklch, rgb and see-through values compare
// as the pixel a reader sees. Images and gradients are not read.
function read(element) {
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = 1;
  const context = canvas.getContext("2d", { willReadFrequently: true });
  const paint = (under, color, alpha) => {
    context.globalAlpha = 1;
    context.fillStyle = under;
    context.fillRect(0, 0, 1, 1);
    context.globalAlpha = alpha;
    context.fillStyle = color;
    context.fillRect(0, 0, 1, 1);
    const [r, g, b] = context.getImageData(0, 0, 1, 1).data;
    return "#" + [r, g, b].map((v) => v.toString(16).padStart(2, "0")).join("");
  };

  const chain = [];
  for (let at = element; at; at = at.parentElement) chain.unshift(at);
  const probe = document.body.appendChild(document.createElement("i"));
  probe.style.color = "Canvas";
  let behind = getComputedStyle(probe).color;
  probe.remove();
  let alpha = 1;
  for (const at of chain) {
    const style = getComputedStyle(at);
    alpha *= Number(style.opacity);
    behind = paint(behind, style.backgroundColor, alpha);
  }

  const style = getComputedStyle(element);
  const box = element.getBoundingClientRect();
  const sides = ["Top", "Right", "Bottom", "Left"];
  const borderWidth = sides.map((s) => parseFloat(style[`border${s}Width`]));
  const drawn = sides.find((s, i) => borderWidth[i] > 0);
  const radius = (corner) => {
    const value = style[`border${corner}Radius`].split(" ")[0];
    const px = value.endsWith("%")
      ? (parseFloat(value) / 100) * box.width
      : parseFloat(value);
    return Math.min(px, box.width / 2, box.height / 2);
  };
  return {
    x: box.x,
    y: box.y,
    width: box.width,
    height: box.height,
    fontSize: parseFloat(style.fontSize),
    fontWeight: Number(style.fontWeight),
    lineHeight:
      style.lineHeight === "normal" ? "normal" : parseFloat(style.lineHeight),
    color: paint(behind, style.color, alpha),
    backgroundColor: behind,
    borderColor: drawn
      ? paint(behind, style[`border${drawn}Color`], alpha)
      : null,
    borderWidth,
    borderRadius: ["TopLeft", "TopRight", "BottomRight", "BottomLeft"].map(
      radius,
    ),
    padding: sides.map((s) => parseFloat(style[`padding${s}`])),
    text: (element.innerText || element.value || element.placeholder || "")
      .replace(/\s+/g, " ")
      .trim(),
  };
}

/**
 * Reads the one visible element a target names. Answers {values}, or
 * {missing} saying why there is no one element to read.
 */
export async function measure(page, target) {
  const found = locate(page, target);
  const count = await found.count();
  if (count === 0) return { missing: "no element matches" };
  if (count > 1) return { missing: `${count} elements match` };
  if (!(await found.isVisible())) return { missing: "not visible" };
  return { values: await found.evaluate(read) };
}
