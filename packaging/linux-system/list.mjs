// Writes and reads the list of garam's Linux (ADR-0477 decisions 6, 7 and 11), which the packages key
// signs (ADR-0487). Usage:
//
//   node list.mjs make <snapshot> <oldest> <release> <oldest app> <number> <builds>
//   node list.mjs seal <list> <signature>
//   node list.mjs open <published file> <list> <signature>
//   node list.mjs files <list>
//   node list.mjs wanted <builds>
//   node list.mjs source <folder> <source> <version>
//   node list.mjs follows <new list> [<published list>]
//   node list.mjs changed <published list> <lock of amd64> <lock of arm64>
//   node list.mjs due <published list> <now>
//
// <builds> holds, for each architecture, linux-<arch>/ as build.sh leaves it. `make` prints the list:
// what it is, its number, which is the time it is made in seconds since 1970, when it was made and when
// it expires, the date of Debian's snapshot the system is of, the date of the oldest system a PC may
// still start, the release whose units it holds, the oldest app that can run it, and by architecture each file with its size and hash and each
// package by name, version and hash. A file missing prints nothing. `seal` prints the one file that is
// published, which holds the signed bytes and their signature, and `open` takes it apart. `files`
// prints each file's hash and its path below the storage's garam/linux-system/. `follows` fails where
// the new list may not replace the published one. `changed` prints `true` where a package differs from the
// published list's, and `due` where the published list expires within two weeks of <now>.
import { createHash } from "node:crypto";
import { readdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { join } from "node:path";

export const PRODUCT = "garam-linux-system";
export const ARCHITECTURES = ["amd64", "arm64"];
export const FILES = [
  ["macos", "cmdline"],
  ["macos", "initrd.img"],
  ["macos", "system.img"],
  ["macos", "vmlinuz"],
  ["windows", "system.tar.zst"],
  // The licences of the packages and where their sources are had.
  ["source", "licenses.tar.zst"],
  ["source", "sources"],
];
const DAY = 24 * 60 * 60;
// How long a list is current: a PC takes no new system from an older one.
export const LIVES = 45 * DAY;
// How long before its end a list is due to be replaced.
const DUE = 14 * DAY;
// A date of Debian's snapshot, whose text orders as its time does.
const SNAPSHOT = /^\d{8}T\d{6}Z$/u;
// A release's version (ADR-0443).
const RELEASE =
  /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-(dev|rc)\.([1-9]\d*))?$/u;
const SHA256 = /^[0-9a-f]{64}$/u;

function check(holds, what) {
  if (!holds) throw new Error(what);
}

const json = (path) => JSON.parse(readFileSync(path, "utf8"));
const date = (seconds) => new Date(seconds * 1000).toISOString();

export function packages(lock) {
  const lines = readFileSync(lock, "utf8").split("\n").filter(Boolean);
  check(lines.length > 0, `${lock} names no package`);
  return lines.map((line) => {
    const [name, version, sha256, more] = line.split(" ");
    check(
      name && version && SHA256.test(sha256 ?? "") && more === undefined,
      `${lock}: ${line} is no package`,
    );
    return { name, version, sha256 };
  });
}

// wanted names the source of every package of the builds, and of what was built into one, each once
// and with the folder its files take below sources/ (ADR-0493).
export function wanted(builds) {
  const sources = new Map();
  const add = (source, version) => {
    check(
      /^[a-z0-9][a-z0-9+.-]+$/u.test(source) &&
        /^([0-9]+:)?[0-9][A-Za-z0-9.+~-]*$/u.test(version),
      `${source} ${version} is no source`,
    );
    const folder = `${source}/${version.replace(":", "_")}`;
    sources.set(folder, { source, version, folder });
  };
  for (const arch of ARCHITECTURES) {
    const file = join(builds, `linux-${arch}`, "source", "sources");
    const lines = readFileSync(file, "utf8")
      .split("\n")
      .filter((line) => line && !line.startsWith("#"));
    check(lines.length > 0, `${file} names no source`);
    for (const line of lines) {
      const [, , source, version] = line.split(" ");
      add(source, version ?? "");
      const built = line.split(" built-using: ")[1];
      for (const part of built ? built.split(", ") : []) {
        const found = /^(\S+) \(= (\S+)\)$/u.exec(part);
        check(found, `${file}: ${part} names no source`);
        add(found[1], found[2]);
      }
    }
  }
  return [...sources.keys()].sort().map((folder) => sources.get(folder));
}

// sourceFiles answers the files of one source, each with its size and hash, once its .dsc names the
// source and version and every other file of the folder with those, and no file that is not there.
export function sourceFiles(folder, source, version) {
  const names = readdirSync(folder).sort();
  const descriptions = names.filter((name) => name.endsWith(".dsc"));
  check(descriptions.length === 1, `${folder} holds no one .dsc`);
  const files = names.map((name) => {
    const bytes = readFileSync(join(folder, name));
    const sha256 = createHash("sha256").update(bytes).digest("hex");
    return { name, size: bytes.length, sha256 };
  });
  const lines = readFileSync(join(folder, descriptions[0]), "utf8").split("\n");
  const said = (field) =>
    lines.find((line) => line.startsWith(`${field}: `))?.slice(field.length + 2);
  check(
    said("Source") === source && said("Version") === version,
    `${descriptions[0]} is of ${said("Source")} ${said("Version")}, not of ${source} ${version}`,
  );
  const start = lines.indexOf("Checksums-Sha256:");
  check(start >= 0, `${descriptions[0]} names no hash`);
  const named = [];
  for (let i = start + 1; lines[i]?.startsWith(" "); i++) {
    const [sha256, size, name] = lines[i].trim().split(" ");
    named.push(`${name} ${size} ${sha256}`);
  }
  const there = files
    .filter((file) => file.name !== descriptions[0])
    .map((file) => `${file.name} ${file.size} ${file.sha256}`);
  check(
    named.sort().join("\n") === there.sort().join("\n"),
    `the files in ${folder} are not those of its .dsc`,
  );
  return files;
}

// order compares two releases: a development build comes before a candidate, and both before the release.
function order(a, b) {
  const parts = (version) => {
    const found = RELEASE.exec(version);
    check(found, `${version} is no release`);
    const [, high, middle, low, stage, n = 0] = found;
    const rank = { dev: 0, rc: 1 }[stage] ?? 2;
    return [high, middle, low, rank, n].map(Number);
  };
  const other = parts(b);
  return parts(a).reduce((said, part, i) => said || part - other[i], 0);
}
const full = (version) => !version.includes("-");

// stamp is a time as Debian's snapshot writes a date.
const stamp = (seconds) => date(seconds).replace(/[-:]|\.\d{3}/gu, "");

// holds says what every list is to hold of itself.
function holds(list) {
  check(list.form === 1, `the list's form is ${list.form}, not 1`);
  check(list.product === PRODUCT, `the list is of ${list.product}`);
  check(
    Number.isSafeInteger(list.number) && list.number > 0,
    `${list.number} is no number of a list`,
  );
  check(
    list.made === date(list.number) &&
      list.expires === date(list.number + LIVES),
    "the list's dates are not those of its number",
  );
  check(list.sources?.length > 0, "the list names no source");
  check(SNAPSHOT.test(list.snapshot), `${list.snapshot} is no snapshot`);
  check(SNAPSHOT.test(list.oldest), `${list.oldest} is no snapshot`);
  check(
    list.oldest <= list.snapshot,
    `the list allows nothing older than ${list.oldest}, and is of ${list.snapshot}`,
  );
  // A date to come would hold every later list to it.
  check(
    list.snapshot <= stamp(list.number),
    `${list.snapshot} is after the list was made`,
  );
  check(
    order(list.oldestApp, list.release) <= 0,
    `release ${list.release} is older than the oldest app it allows, ${list.oldestApp}`,
  );
  return list;
}

export function make(snapshot, oldest, release, oldestApp, number, builds) {
  check(RELEASE.test(release), `${release} is no release`);
  const folder = `${snapshot}-${release}`;
  const architectures = {};
  for (const arch of ARCHITECTURES) {
    const out = join(builds, `linux-${arch}`);
    architectures[arch] = {
      files: FILES.map(([system, name]) => {
        const file = join(out, system, name);
        const size = statSync(file).size;
        check(size > 0, `${file} is empty`);
        const sha256 = createHash("sha256")
          .update(readFileSync(file))
          .digest("hex");
        const path = `${folder}/${arch}/${system}/${name}`;
        return { system, name, path, size, sha256 };
      }),
      packages: packages(join(out, "lock")),
    };
  }
  const sources = wanted(builds).map(({ source, version, folder }) => ({
    source,
    version,
    files: sourceFiles(
      join(builds, "sources", folder),
      source,
      version,
    ).map((file) => ({ ...file, path: `sources/${folder}/${file.name}` })),
  }));
  return holds({
    form: 1,
    product: PRODUCT,
    number,
    made: date(number),
    expires: date(number + LIVES),
    snapshot,
    oldest,
    release,
    oldestApp,
    architectures,
    sources,
  });
}

export function seal(list, signature) {
  return {
    signed: readFileSync(list).toString("base64"),
    signature: readFileSync(signature, "utf8"),
  };
}

export function open(published, list, signature) {
  const sealed = json(published);
  check(
    typeof sealed.signed === "string" && typeof sealed.signature === "string",
    `${published} is no signed list`,
  );
  writeFileSync(list, Buffer.from(sealed.signed, "base64"));
  writeFileSync(signature, sealed.signature);
}

export function follows(next, published) {
  holds(next);
  if (published === undefined) return;
  holds(published);
  check(
    next.number > published.number,
    `the published list is number ${published.number}, not before ${next.number}`,
  );
  check(
    next.snapshot >= published.snapshot,
    `the published system is of ${published.snapshot}, after ${next.snapshot}`,
  );
  check(
    next.oldest >= published.oldest,
    `the published list allows nothing older than ${published.oldest}, and this one would allow ${next.oldest}`,
  );
  check(
    order(next.release, published.release) >= 0,
    `the published list holds release ${published.release}, after ${next.release}`,
  );
  // One list serves every PC, so once a release has gone out no development build or candidate does.
  check(
    full(next.release) || !full(published.release),
    `the published list holds a release, and ${next.release} is none`,
  );
}

export function changed(published, locks) {
  holds(published);
  const said = (list) =>
    list.map((p) => `${p.name} ${p.version} ${p.sha256}`).join("\n");
  return ARCHITECTURES.some(
    (arch, i) =>
      said(published.architectures[arch].packages) !== said(packages(locks[i])),
  );
}

export function due(published, now) {
  holds(published);
  return published.number + LIVES - now < DUE;
}

const [verb, ...args] = process.argv.slice(2);
switch (`${verb}:${args.length}`) {
  case "make:6": {
    const [snapshot, oldest, release, oldestApp, number, builds] = args;
    const list = make(
      snapshot,
      oldest,
      release,
      oldestApp,
      Number(number),
      builds,
    );
    process.stdout.write(`${JSON.stringify(list, null, 2)}\n`);
    break;
  }
  case "seal:2":
    process.stdout.write(`${JSON.stringify(seal(...args))}\n`);
    break;
  case "open:3":
    open(...args);
    break;
  case "files:1": {
    const list = holds(json(args[0]));
    for (const { files } of [
      ...Object.values(list.architectures),
      ...list.sources,
    ])
      for (const file of files) console.log(`${file.sha256} ${file.path}`);
    break;
  }
  case "wanted:1":
    for (const { source, version, folder } of wanted(args[0]))
      console.log(`${source} ${version} ${folder}`);
    break;
  case "source:3":
    console.log(JSON.stringify(sourceFiles(...args)));
    break;
  case "follows:1":
  case "follows:2":
    follows(json(args[0]), args[1] && json(args[1]));
    break;
  case "changed:3":
    console.log(changed(json(args[0]), args.slice(1)));
    break;
  case "due:2":
    console.log(due(json(args[0]), Number(args[1])));
    break;
  default:
    console.error(
      "list.mjs: takes make, seal, open, files, wanted, source, follows, changed or due",
    );
    process.exit(2);
}
