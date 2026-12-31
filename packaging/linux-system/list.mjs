// Writes and reads the list of garam's Linux (ADR-0477 decisions 6, 7 and 11), which the packages key
// signs (ADR-0487). Usage:
//
//   node list.mjs make <snapshot> <oldest> <release> <number> <builds>
//   node list.mjs seal <list> <signature>
//   node list.mjs open <published file> <list> <signature>
//   node list.mjs files <list>
//   node list.mjs follows <new list> [<published list>]
//   node list.mjs changed <published list> <lock of amd64> <lock of arm64>
//   node list.mjs due <published list> <now>
//
// <builds> holds, for each architecture, linux-<arch>/ as build.sh leaves it. `make` prints the list:
// its number, which is the time it is made in seconds since 1970, when it was made and when it expires,
// the date of Ubuntu's snapshot the system is of, the date of the oldest system a PC may still start,
// the release whose units it holds, and by architecture each file with its size and hash and each
// package by name, version and hash. A file missing prints nothing. `seal` prints the one file that is
// published, which holds the signed bytes and their signature, and `open` takes it apart. `files`
// prints the path of each file, below the storage's garam/linux-system/. `follows` fails where the new
// list may not replace the published one. `changed` prints `true` where a package differs from the
// published list's, and `due` where the published list expires within two weeks of <now>.
import { createHash } from "node:crypto";
import { readFileSync, statSync, writeFileSync } from "node:fs";
import { join } from "node:path";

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
// A date of Ubuntu's snapshot, whose text orders as its time does.
const SNAPSHOT = /^\d{8}T\d{6}Z$/u;
const RELEASE = /^\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$/u;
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

// dates holds what a list says of itself against what every list is to hold.
function dates(list) {
  check(list.form === 1, `the list's form is ${list.form}, not 1`);
  check(
    Number.isSafeInteger(list.number) && list.number > 0,
    `${list.number} is no number of a list`,
  );
  check(
    list.made === date(list.number) &&
      list.expires === date(list.number + LIVES),
    "the list's dates are not those of its number",
  );
  check(SNAPSHOT.test(list.snapshot), `${list.snapshot} is no snapshot`);
  check(SNAPSHOT.test(list.oldest), `${list.oldest} is no snapshot`);
  check(
    list.oldest <= list.snapshot,
    `the list allows nothing older than ${list.oldest}, and is of ${list.snapshot}`,
  );
  return list;
}

export function make(snapshot, oldest, release, number, builds) {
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
  return dates({
    form: 1,
    number,
    made: date(number),
    expires: date(number + LIVES),
    snapshot,
    oldest,
    release,
    architectures,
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
  dates(next);
  if (published === undefined) return;
  dates(published);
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
}

export function changed(published, locks) {
  dates(published);
  const said = (list) =>
    list.map((p) => `${p.name} ${p.version} ${p.sha256}`).join("\n");
  return ARCHITECTURES.some(
    (arch, i) =>
      said(published.architectures[arch].packages) !== said(packages(locks[i])),
  );
}

export function due(published, now) {
  dates(published);
  return published.number + LIVES - now < DUE;
}

const [verb, ...args] = process.argv.slice(2);
switch (`${verb}:${args.length}`) {
  case "make:5": {
    const [snapshot, oldest, release, number, builds] = args;
    const list = make(snapshot, oldest, release, Number(number), builds);
    process.stdout.write(`${JSON.stringify(list, null, 2)}\n`);
    break;
  }
  case "seal:2":
    process.stdout.write(`${JSON.stringify(seal(...args))}\n`);
    break;
  case "open:3":
    open(...args);
    break;
  case "files:1":
    for (const { files } of Object.values(dates(json(args[0])).architectures))
      for (const file of files) console.log(file.path);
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
      "list.mjs: takes make, seal, open, files, follows, changed or due",
    );
    process.exit(2);
}
