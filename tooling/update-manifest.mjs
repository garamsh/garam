// Writes and reads `update.json` for tooling/update-bundle.sh (ADR-0395).
// Usage:
//
//   node update-manifest.mjs facts <bot.json> <app.json> <release.json>
//   node update-manifest.mjs make <version> <date> <facts.json> <files-dir> <archive>
//   node update-manifest.mjs archive <update.json> <dir>
//   node update-manifest.mjs check <update.json> <files-dir> <tar-listing> <tar>
//   node update-manifest.mjs packages <update.json> <dir>
//   node update-manifest.mjs check-packages <packages.json> <update.json> <dir>
//
// `facts` puts together what each module's cmd/release-facts printed, the
// runner protocols and the data forms, and what packaging/release.json
// says of the release. `make` prints the manifest of the programs in
// <files-dir>, with those facts.
// A program missing or one more, or a fact missing or one more, prints
// nothing. `archive` holds the manifest against the rules `make` has and
// prints the name of the archive in <dir> where its size and hash hold.
// `check` holds an unpacked archive, its listing and the tar itself
// against the manifest. `packages` prints the packages.json of the
// packages in <dir>, of the version the manifest is of, and nothing
// where it holds none. `check-packages` holds one against <dir>.
import { createHash } from "node:crypto";
import {
  closeSync,
  lstatSync,
  openSync,
  readFileSync,
  readSync,
  readdirSync,
} from "node:fs";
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
const TARGET = { product: "garam", system: "linux", architecture: "amd64" };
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

// below says whether version a comes before b (semver.org §11).
export function below(a, b) {
  const parts = (v) => {
    const [, core, pre] = /^([^-]*)(?:-(.*))?$/u.exec(v);
    return [core.split("."), pre === undefined ? [] : pre.split(".")];
  };
  const [[coreA, preA], [coreB, preB]] = [parts(a), parts(b)];
  const order = (x, y) => {
    const [nx, ny] = [x, y].map((p) => /^\d+$/u.test(p));
    if (nx && ny) return Number(BigInt(x) - BigInt(y));
    if (nx !== ny) return nx ? -1 : 1;
    return x < y ? -1 : Number(x > y);
  };
  for (let i = 0; i < 3; i++) {
    const by = order(coreA[i], coreB[i]);
    if (by !== 0) return by < 0;
  }
  if (preA.length === 0 || preB.length === 0)
    return preA.length > 0 && preB.length === 0;
  for (let i = 0; i < Math.min(preA.length, preB.length); i++) {
    const by = order(preA[i], preB[i]);
    if (by !== 0) return by < 0;
  }
  return preA.length < preB.length;
}

// followsOf is the oldest version `version` may follow. One that is not
// below it would let nobody move to it.
function followsOf(value, version) {
  if (!below(versionOf(value, "follows"), version))
    throw new Error(`follows is ${value}, not below ${version}`);
  return value;
}

function urgentOf(why) {
  if (typeof why !== "string" || !/^[^\p{Cc}]{1,200}$/u.test(why))
    throw new Error("the urgent why is no line of 1 to 200");
  return why;
}

const protocolsOf = (value) =>
  range(value, "oldest", "newest", "the runner protocols");

const dataOf = (value) =>
  Object.fromEntries(
    Object.keys(members(value, ["app", "daemon"], "the data forms"))
      .sort()
      .map((part) => [
        part,
        range(value[part], "oldestReader", "writes", `${part}'s data`),
      ]),
  );

function dateOf(date) {
  if (!DATE.test(date) || Number.isNaN(Date.parse(date)))
    throw new Error(`the date is ${date}, not a UTC time to the second`);
  return date;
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
    follows: followsOf(release.follows, version),
    systemPart: count(release.systemPart, "systemPart"),
    runnerProtocols: protocolsOf(facts.runnerProtocols),
    data: dataOf(facts.data),
  };
  if (release.urgent !== null) {
    const { version: of, why } = members(
      release.urgent,
      ["version", "why"],
      "release.json's urgent",
    );
    versionOf(of, "release.json's urgent version");
    // One left from an earlier release says nothing of this one.
    if (urgentOf(why) && of === version) said.urgent = why;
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
  dateOf(date);
  const files = programsIn(dir);
  for (const f of files) {
    if (f.mode !== MODE) throw new Error(`${f.path} has mode ${f.mode}`);
    sizeAndHash(f, f.path);
  }
  return {
    ...TARGET,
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

// hold holds a manifest to what `make` writes, and to no member more.
export function hold(manifest) {
  const { urgent, ...rest } = manifest ?? {};
  members(
    rest,
    [
      ...Object.keys(TARGET),
      ...["version", "date", "follows", "systemPart"],
      ...["runnerProtocols", "data", "archive", "files"],
    ],
    "update.json",
  );
  for (const [name, value] of Object.entries(TARGET))
    if (rest[name] !== value)
      throw new Error(`the ${name} is ${rest[name]}, not ${value}`);
  followsOf(rest.follows, versionOf(rest.version, "the version"));
  dateOf(rest.date);
  count(rest.systemPart, "systemPart");
  protocolsOf(rest.runnerProtocols);
  dataOf(rest.data);
  if (urgent !== undefined) urgentOf(urgent);
  members(rest.archive, ["name", "size", "sha256"], "the archive");
  if (!Array.isArray(rest.files)) throw new Error("files is no list");
  for (const file of rest.files)
    members(file, ["path", "size", "mode", "sha256"], "a file");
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

// endsAsMade throws where the tar holds more than its entries and the
// zeros GNU tar fills its last 10240-byte record with.
function endsAsMade(manifest, tar) {
  const blocks = (size) => 512 * (1 + Math.ceil(size / 512));
  const entries = manifest.files.reduce((sum, f) => sum + blocks(f.size), 0);
  const want = 10240 * Math.ceil((entries + 1024) / 10240);
  const size = lstatSync(tar).size;
  if (size !== want)
    throw new Error(`the archive unpacks to ${size} bytes, not ${want}`);
  const tail = Buffer.alloc(size - entries, 1);
  const file = openSync(tar);
  try {
    readSync(file, tail, 0, tail.length, entries);
  } finally {
    closeSync(file);
  }
  if (tail.some((byte) => byte !== 0))
    throw new Error("the archive holds data after its end");
}

export function check({ manifest, dir, listing, tar }) {
  hold(manifest);
  const entries = listing.split("\n").filter(Boolean);
  if (entries.length !== manifest.files.length)
    throw new Error(`the archive holds ${entries.length} entries`);
  for (const entry of entries)
    if (!entry.startsWith("-r-x------ 0/0 "))
      throw new Error(`the archive holds ${entry}`);
  if (JSON.stringify(programsIn(dir)) !== JSON.stringify(manifest.files))
    throw new Error("a program is not the one listed");
  endsAsMade(manifest, tar);
}

// packageNames are the package files of a version, by their format.
const packageNames = (version) => ({
  arch: `garam-${version}-x86_64.pkg.tar.zst`,
  deb: `garam_${version}_amd64.deb`,
  rpm: `garam-${version}.x86_64.rpm`,
});

// packagesIn is what packages.json says of the packages in `dir`, and
// undefined where it holds none.
export function packagesIn({ version }, dir) {
  const names = packageNames(versionOf(version, "the version"));
  const packages = Object.entries(names).flatMap(([format, name]) => {
    const path = join(dir, name);
    const stat = lstatSync(path, { throwIfNoEntry: false });
    if (stat === undefined) return [];
    if (!stat.isFile()) throw new Error(`${name} is no regular file`);
    return [{ format, name, size: stat.size, sha256: digest(path) }];
  });
  if (packages.length === 0) return undefined;
  return { ...TARGET, version, packages };
}

export function checkPackages(said, manifest, dir) {
  if (JSON.stringify(said) !== JSON.stringify(packagesIn(manifest, dir)))
    throw new Error("packages.json is not of the packages that lie here");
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
    const manifest = read(args[0]);
    hold(manifest);
    process.stdout.write(`${archiveIn(manifest, args[1])}\n`);
  } else if (verb === "check" && args.length === 4) {
    const [manifest, dir, listing, tar] = args;
    check({
      manifest: read(manifest),
      dir,
      listing: readFileSync(listing, "utf8"),
      tar,
    });
  } else if (verb === "packages" && args.length === 2) {
    const packages = packagesIn(read(args[0]), args[1]);
    if (packages !== undefined)
      process.stdout.write(`${JSON.stringify(packages, null, 2)}\n`);
  } else if (verb === "check-packages" && args.length === 3) {
    checkPackages(read(args[0]), read(args[1]), args[2]);
  } else {
    throw new Error("takes one of the verbs its head names");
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
