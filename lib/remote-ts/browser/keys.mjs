// Whether an approved browser can keep its keys: keys that no script
// can export, stored in IndexedDB, and still of use after the browser
// was closed (ADR-0457 §8 and §9). It runs in the engines that
// BROWSERS names, all three where it names none.
import assert from "node:assert/strict";
import { mkdtemp, rm } from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, before, test } from "node:test";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";
import * as playwright from "playwright-core";

const engines = (process.env.BROWSERS || "chromium,firefox,webkit").split(",");
let server;
let address;

before(async () => {
  const { outputFiles } = await build({
    entryPoints: [fileURLToPath(new URL("page.ts", import.meta.url))],
    bundle: true,
    write: false,
    format: "iife",
  });
  const script = outputFiles[0].contents;
  server = createServer((request, response) => {
    const js = request.url === "/page.js";
    response.setHeader("content-type", js ? "text/javascript" : "text/html");
    response.end(js ? script : '<script src="/page.js"></script>');
  });
  await new Promise((done) => server.listen(0, "127.0.0.1", done));
  // A loopback address is a secure context, which WebCrypto asks for.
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
      assert.deepEqual(
        { atOnce: made.lost, afterRestart: found.lost },
        { atOnce: [], afterRestart: [] },
        "the keys that are not read back",
      );
      assert.deepEqual(found.publicKeys, made.publicKeys);
      assert.equal(found.extractable, 0);
      assert.deepEqual(found.exportable, []);
      assert.equal(found.opened, found.plain);
      assert.equal(found.copied, found.plain);
      assert.ok(found.signedBefore, "what was signed before verifies");
      assert.ok(found.signsStill, "the key read back signs");
    } finally {
      await rm(profile, { recursive: true, force: true });
    }
  });
}
