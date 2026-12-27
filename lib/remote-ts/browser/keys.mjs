// Whether an approved browser can keep its keys: keys that no script
// can export, stored in IndexedDB, and still of use after the browser
// was closed (ADR-0457 §8 and §9). It runs in the engines that
// BROWSERS names, all three where it names none.
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, before, test } from "node:test";
import * as playwright from "playwright-core";
import { kept } from "./kept.mjs";
import { serve } from "./server.mjs";

const engines = (process.env.BROWSERS || "chromium,firefox,webkit").split(",");
let server;
let address;

before(async () => {
  server = await serve('<script src="/page.js"></script>', 0);
  address = `http://127.0.0.1:${server.address().port}/`;
});

after(() => server?.close());

// Runs one function of page.ts in a browser started on a profile, and
// closes the browser.
async function run(engine, profile, name) {
  const browser = await playwright[engine].launchPersistentContext(profile);
  try {
    const page = await browser.newPage();
    await page.goto(address);
    return await page.evaluate((name) => globalThis.device[name](), name);
  } finally {
    await browser.close();
  }
}

for (const engine of engines) {
  test(`${engine} keeps keys that cannot be exported`, async () => {
    const profile = await mkdtemp(join(tmpdir(), `remote-ts-${engine}-`));
    try {
      const made = await run(engine, profile, "make");
      const found = await run(engine, profile, "use");
      kept(made, { atOnce: made.lost, afterRestart: found.lost }, found);
    } finally {
      await rm(profile, { recursive: true, force: true });
    }
  });
}
