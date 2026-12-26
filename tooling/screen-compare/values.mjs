// Prints what a design file gives an element, to copy before building.
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";

import { launch } from "./browser.mjs";
import { show } from "./diff.mjs";
import { measure, open, settle } from "./measure.mjs";

/** The values of every element each selector matches in file. */
export async function values(file, selectors, view, scale) {
  const browser = await launch();
  try {
    const page = await open(browser, pathToFileURL(resolve(file)).href, view);
    await settle(page);
    const out = [];
    for (const selector of selectors) {
      const count = await page.locator(selector).count();
      if (!count) out.push(`${selector}: no element matches`);
      for (let nth = 0; nth < count; nth++) {
        const { values, missing } = await measure(page, { selector, nth });
        const name = count > 1 ? `${selector} [${nth}]` : selector;
        if (missing) out.push(`${name}: ${missing}`);
        else {
          const lines = Object.entries(values).map(([property, value]) => {
            const right =
              property === "fontSize"
                ? scale?.fontSizes
                : property === "padding" && scale?.spacings;
            const written = `  ${property}: ${show(value)}`;
            if (!right) return written;
            const steps = [value].flat().map((v) => right(v).join(" or "));
            const off = steps.join() !== [value].flat().join();
            return off ? `${written} (scale: ${steps.join(", ")})` : written;
          });
          out.push([name, ...lines].join("\n"));
        }
      }
    }
    return out.join("\n") + "\n";
  } finally {
    await browser.close();
  }
}
