// The check of keys.mjs in Safari itself, driven by safaridriver over
// WebDriver. An automation window keeps nothing after it closes, so
// only what is read back in the same window is asked here.
import { spawn } from "node:child_process";
import { test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import { kept } from "./kept.mjs";
import { serve } from "./server.mjs";

const DRIVER = "http://127.0.0.1:4445";

async function call(method, path, body) {
  const response = await fetch(DRIVER + path, {
    method,
    body: body && JSON.stringify(body),
  });
  const { value } = await response.json();
  if (!response.ok) throw new Error(`${value.error}: ${value.message}`);
  return value;
}

async function ready() {
  for (let tries = 0; tries < 50; tries++) {
    try {
      return await call("GET", "/status");
    } catch {
      await sleep(200);
    }
  }
  throw new Error("safaridriver did not start");
}

// Runs one function of page.ts in the window of a session.
async function run(session, name) {
  const answer = await call("POST", `/session/${session}/execute/async`, {
    script: `const [name, done] = arguments;
      device[name]().then(
        (value) => done({ value }),
        (error) => done({ error: error.name + ": " + error.message }),
      );`,
    args: [name],
  });
  if (answer.error) throw new Error(answer.error);
  return answer.value;
}

test("safari keeps keys that cannot be exported", async () => {
  const server = await serve('<script src="/page.js"></script>', 0);
  const url = `http://127.0.0.1:${server.address().port}/`;
  const driver = spawn("safaridriver", ["-p", "4445"], { stdio: "inherit" });
  try {
    await ready();
    const { sessionId, capabilities } = await call("POST", "/session", {
      capabilities: { alwaysMatch: { browserName: "safari" } },
    });
    console.log("Safari", capabilities.browserVersion);
    try {
      const open = () => call("POST", `/session/${sessionId}/url`, { url });
      await open();
      const made = await run(sessionId, "make");
      await open();
      const found = await run(sessionId, "use");
      kept(made, { atOnce: made.lost, afterReload: found.lost }, found);
    } finally {
      await call("DELETE", `/session/${sessionId}`);
    }
  } finally {
    driver.kill();
    server.close();
  }
});
