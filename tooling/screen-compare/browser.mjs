// The browser the tool measures in: the chrome-headless-shell build
// that bot/browser/chrome-for-testing.json pins, fetched once into the
// user's cache and checked against the pinned digest.
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  renameSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";
import { chromium } from "playwright-core";

const PIN = new URL(
  "../../bot/browser/chrome-for-testing.json",
  import.meta.url,
);
const BASE = "https://storage.googleapis.com/chrome-for-testing-public";
const BINARY = "chrome-headless-shell-linux64/chrome-headless-shell";

async function pinnedBinary() {
  const { version, sha256 } = JSON.parse(readFileSync(PIN, "utf8"));
  const cache = join(
    process.env.XDG_CACHE_HOME || join(homedir(), ".cache"),
    "garam-screen-compare",
  );
  const home = join(cache, version);
  if (existsSync(join(home, BINARY))) return join(home, BINARY);

  const url = `${BASE}/${version}/linux64/chrome-headless-shell-linux64.zip`;
  process.stderr.write(`screen-compare: fetching ${url}\n`);
  const answer = await fetch(url);
  if (!answer.ok) throw new Error(`${url} answered ${answer.status}`);
  const zip = Buffer.from(await answer.arrayBuffer());
  const got = createHash("sha256").update(zip).digest("hex");
  if (got !== sha256)
    throw new Error(`the zip of ${version} has sha256 ${got}, not ${sha256}`);

  mkdirSync(cache, { recursive: true });
  const work = mkdtempSync(join(cache, "fetch-"));
  try {
    writeFileSync(join(work, "build.zip"), zip);
    execFileSync("unzip", ["-q", "build.zip", "-d", "out"], { cwd: work });
    // Another run may have put the build there meanwhile.
    try {
      renameSync(join(work, "out"), home);
    } catch (error) {
      if (!existsSync(join(home, BINARY))) throw error;
    }
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
  return join(home, BINARY);
}

/** Starts the pinned browser, or the one SCREEN_COMPARE_BROWSER names. */
export async function launch() {
  const executablePath =
    process.env.SCREEN_COMPARE_BROWSER || (await pinnedBinary());
  return chromium.launch({ executablePath });
}
