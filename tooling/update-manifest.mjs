// Writes and reads `update.json` for tooling/update-bundle.sh (ADR-0395).
// Usage:
//
//   node update-manifest.mjs facts <bot.json> <app.json> <release.json>
//   node update-manifest.mjs make <version> <date> <facts.json> <files-dir> <archive>
//   node update-manifest.mjs archive <update.json> <dir>
//   node update-manifest.mjs check <update.json> <files-dir> <tar-listing>
//
// `facts` puts together what each module's cmd/release-facts printed, the
// runner protocols and the data forms, and what packaging/release.json
// says of the release. `make` prints the manifest of the programs in
// <files-dir>, with those facts.
// A program missing or one more, or a fact missing or one more, prints
// nothing. `archive` prints the name of the archive in <dir>
// where its size and hash hold. `check` holds an
// unpacked archive and its listing against the manifest.
import { createHash } from "node:crypto";
import { lstatSync, readFileSync, readdirSync } from "node:fs";
import { basename, join } from "node:path";
import { pathToFileURL } from "node:url";

// The programs of a version, by their path in its folder.
export const PROGRAMS = [
  "acp-adapter",
  "claude-adapter",
  "garam-bot",
  "garam-desktop",
  "sluice",
];
const MODE = "0500";
const VERSION =
  /^(0|[1-9]\d*)(\.(0|[1-9]\d*)){2}(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$/u;
const DATE = /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$/u;
const SHA256 = /^[0-9a-f]{64}$/u;

const digest = (path) =>
  createHash("sha256").update(readFileSync(path)).digest("hex");

function members(value, want, what) {
  const got =
    value !== null && typeof value === "object" && !Array.isArray(value)
      ? Object.keys(value).sort().join()
      : typeof value;
  if (got !== [...want].sort().join())
    throw new Error(`${what} holds ${got}, not ${want.join()}`);
  return value;
}

function count(value, what) {
  if (!Number.isSafeInteger(value) || value < 1)
    throw new Error(`${what} is ${value}, not a number from 1`);
  return value;
}

function range(value, low, high, what) {
  members(value, [low, high], what);
  if (count(value[low], what) > count(value[high], what))
    throw new Error(`${what}: ${low} is above ${high}`);
  return { [low]: value[low], [high]: value[high] };
}

function versionOf(value, what) {
  if (typeof value !== "string" || !VERSION.test(value))
    throw new Error(`${what} is ${value}, not a version`);
  return value;
}

function sizeAndHash(value, what) {
  if (!Number.isSafeInteger(value.size) || value.size < 1)
    throw new Error(`${what} has no size`);
  if (!SHA256.test(value.sha256)) throw new Error(`${what} has no SHA-256`);
}

// factsOf is what the code and the release say, for `version`.
function factsOf(facts, version) {
  members(facts, ["runnerProtocols", "data", "release"], "the facts");
  const { release } = facts;
  members(release, ["follows", "systemPart", "urgent"], "release.json");
  const said = {
    follows: versionOf(release.follows, "release.json's follows"),
    systemPart: count(release.systemPart, "release.json's systemPart"),
    runnerProtocols: range(
      facts.runnerProtocols,
      "oldest",
      "newest",
      "the runner protocols",
    ),
    data: Object.fromEntries(
      Object.keys(members(facts.data, ["app", "daemon"], "the data forms"))
        .sort()
        .map((part) => [
          part,
          range(facts.data[part], "oldestReader", "writes", `${part}'s data`),
        ]),
    ),
  };
  if (release.urgent !== null) {
    const { version: of, why } = members(
      release.urgent,
      ["version", "why"],
      "release.json's urgent",
    );
    versionOf(of, "release.json's urgent version");
    if (typeof why !== "string" || !/^[^\p{Cc}]{1,200}$/u.test(why))
      throw new Error("release.json's urgent why is no line of 1 to 200");
    // One left from an earlier release says nothing of this one.
    if (of === version) said.urgent = why;
  }
  return said;
}

// programsIn is each program of a folder that holds those and no more.
function programsIn(dir) {
  const names = readdirSync(dir).sort();
  if (names.join() !== PROGRAMS.join())
    throw new Error(`the programs are ${names.join()}, not ${PROGRAMS.join()}`);
  return names.map((path) => {
    const file = join(dir, path);
    const stat = lstatSync(file);
    if (!stat.isFile()) throw new Error(`${path} is no regular file`);
    const mode = (stat.mode & 0o7777).toString(8).padStart(4, "0");
    return { path, size: stat.size, mode, sha256: digest(file) };
  });
}

export function make({ version, date, facts, dir, archive }) {
  versionOf(version, "the version");
  if (!DATE.test(date) || Number.isNaN(Date.parse(date)))
    throw new Error(`the date is ${date}, not a UTC time to the second`);
  const files = programsIn(dir);
  for (const f of files) {
    if (f.mode !== MODE) throw new Error(`${f.path} has mode ${f.mode}`);
    sizeAndHash(f, f.path);
  }
  return {
    product: "garam",
    system: "linux",
    architecture: "amd64",
    version,
    date,
    ...factsOf(facts, version),
    archive: {
      name: basename(archive),
      size: lstatSync(archive).size,
      sha256: digest(archive),
    },
    files,
  };
}

// archiveIn is the name of the archive in `dir`, a plain one, whose
// size and hash the manifest gives.
export function archiveIn(manifest, dir) {
  const name = `garam-${versionOf(manifest?.version, "the version")}-linux-amd64.tar.gz`;
  const said = manifest.archive;
  if (said?.name !== name)
    throw new Error(`the archive's name is ${said?.name}`);
  const path = join(dir, name);
  const stat = lstatSync(path, { throwIfNoEntry: false });
  if (!stat?.isFile()) throw new Error(`${dir} holds no ${name}`);
  if (stat.size !== said.size || digest(path) !== said.sha256)
    throw new Error("the archive's size or SHA-256 is another");
  return name;
}

export function check({ manifest, dir, listing }) {
  const entries = listing.split("\n").filter(Boolean);
  if (entries.length !== manifest.files.length)
    throw new Error(`the archive holds ${entries.length} entries`);
  for (const entry of entries)
    if (!entry.startsWith("-r-x------ 0/0 "))
      throw new Error(`the archive holds ${entry}`);
  if (JSON.stringify(programsIn(dir)) !== JSON.stringify(manifest.files))
    throw new Error("a program is not the one listed");
}

function main([verb, ...args]) {
  const read = (path) => JSON.parse(readFileSync(path, "utf8"));
  if (verb === "facts" && args.length === 3) {
    const [bot, app, release] = args.map(read);
    members(bot, ["runnerProtocols", "data"], "the daemon's facts");
    members(app, ["data"], "the app's facts");
    const data = { ...app.data, ...bot.data };
    const { runnerProtocols } = bot;
    process.stdout.write(
      `${JSON.stringify({ runnerProtocols, data, release })}\n`,
    );
  } else if (verb === "make" && args.length === 5) {
    const [version, date, facts, dir, archive] = args;
    const manifest = make({ version, date, facts: read(facts), dir, archive });
    process.stdout.write(`${JSON.stringify(manifest, null, 2)}\n`);
  } else if (verb === "archive" && args.length === 2) {
    process.stdout.write(`${archiveIn(read(args[0]), args[1])}\n`);
  } else if (verb === "check" && args.length === 3) {
    const [manifest, dir, listing] = args;
    check({
      manifest: read(manifest),
      dir,
      listing: readFileSync(listing, "utf8"),
    });
  } else {
    throw new Error("takes facts, make, archive or check, as its head says");
  }
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? "").href) {
  try {
    main(process.argv.slice(2));
  } catch (error) {
    process.stderr.write(`update-manifest: ${error.message}\n`);
    process.exit(1);
  }
}
