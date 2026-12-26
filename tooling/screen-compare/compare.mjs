// Runs a pair list: every size and theme at once, each giving its rows
// and a picture of the design beside the screen.
import { existsSync, mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";

import { launch } from "./browser.mjs";
import { enlarge, trouble } from "./large-text.mjs";
import { diff } from "./diff.mjs";
import { locate, measure, open, settle } from "./measure.mjs";
import { report } from "./report.mjs";

async function beside(browser, design, screen, { width, height }) {
  const page = await browser.newPage({
    viewport: { width: width * 2 + 16, height: height + 28 },
  });
  const side = (label, png) =>
    `<figure><figcaption>${label}</figcaption>` +
    `<img width="${width}" src="data:image/png;base64,${png.toString("base64")}"></figure>`;
  await page.setContent(
    `<style>body{margin:0;display:flex;gap:16px;background:#e0218a;font:14px/28px sans-serif}` +
      `figure{margin:0;background:#fff;color:#000}figcaption{padding:0 8px}img{display:block}</style>` +
      side("Design", design) +
      side("Screen", screen),
  );
  const both = await page.screenshot();
  await page.close();
  return both;
}

async function oneView(browser, list, view, out, largeText) {
  const file = list.design(view);
  if (!existsSync(file)) throw new Error(`no design file at ${file}`);
  const design = await open(browser, pathToFileURL(file).href, view, list);
  const screen = await open(browser, list.url, view, list);
  for (const { action, target } of list.steps) {
    const found = locate(screen, target);
    if (action === "click") await found.click();
    else await found.waitFor();
  }
  await settle(design);
  await settle(screen);

  const found = [];
  let before = null;
  for (const pair of list.pairs) {
    const a = await measure(design, pair.design);
    const b = await measure(screen, pair.screen);
    for (const [side, reading] of [
      ["design", a],
      ["screen", b],
    ])
      if (reading.missing)
        found.push({
          pair: pair.name,
          property: "element",
          design: side === "design" ? reading.missing : "",
          screen: side === "screen" ? reading.missing : "",
          difference: "not found",
          kind: "fail",
        });
    const both = a.values && b.values;
    if (both)
      for (const row of diff(
        a.values,
        b.values,
        before,
        pair.differs,
        list.scale,
      ))
        found.push({ pair: pair.name, ...row });
    before = both ? { design: a.values, screen: b.values } : null;
  }

  const name = `${view.width}x${view.height}-${view.theme}`;
  writeFileSync(
    join(out, `${name}.png`),
    await beside(
      browser,
      await design.screenshot(),
      await screen.screenshot(),
      view,
    ),
  );
  if (largeText) {
    await enlarge(screen);
    await screen.screenshot({ path: join(out, `${name}-text200.png`) });
    for (const row of await trouble(screen, list.pairs))
      found.push({ ...row, kind: "large" });
  }
  await design.context().close();
  await screen.context().close();
  return { view: name, found };
}

/**
 * Compares what list names, writes report.md and the pictures into out,
 * and answers the report and whether every pair passed.
 */
export async function compare(list, out, { largeText = false } = {}) {
  mkdirSync(out, { recursive: true });
  const views = list.sizes.flatMap((size) =>
    list.themes.map((theme) => ({ ...size, theme })),
  );
  const browser = await launch();
  try {
    const results = await Promise.all(
      views.map((view) => oneView(browser, list, view, out, largeText)),
    );
    const text = report(results, list.pairs.length);
    writeFileSync(join(out, "report.md"), text);
    const passed = !results.some((r) =>
      r.found.some((row) => row.kind === "fail"),
    );
    return { text, passed };
  } finally {
    await browser.close();
  }
}
