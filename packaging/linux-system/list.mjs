// Writes and reads the list of garam's Linux (ADR-0477 decisions 6, 7 and 11), which the packages key
// signs. Usage:
//
//   node list.mjs make <snapshot> <oldest> <release> <builds>
//   node list.mjs files <list.json>
//   node list.mjs follows <new list.json> [<published list.json>]
//   node list.mjs changed <published list.json> <lock of amd64> <lock of arm64>
//
// <builds> holds, for each architecture, linux-<arch>/ as build.sh leaves it. `make` prints the list:
// the date of Ubuntu's snapshot the system is of, the date of the oldest system a PC may still start,
// the release whose units it holds, and by architecture each file with its size and hash and each
// package by name, version and hash. A file missing prints nothing. `files` prints the path of each
// file, below the storage's garam/linux-system/. `follows` fails where the new list may not replace the
// published one. `changed` prints `true` where a package differs from the published list's.
import { createHash } from "node:crypto";
import { readFileSync, statSync } from "node:fs";
import { join } from "node:path";

export const ARCHITECTURES = ["amd64", "arm64"];
export const FILES = [
  ["macos", "cmdline"],
  ["macos", "initrd.img"],
  ["macos", "system.img"],
  ["macos", "vmlinuz"],
  ["windows", "system.tar.zst"],
];
// A date of Ubuntu's snapshot, whose text orders as its time does.
const SNAPSHOT = /^\d{8}T\d{6}Z$/u;
const RELEASE = /^\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$/u;
const SHA256 = /^[0-9a-f]{64}$/u;

function check(holds, what) {
  if (!holds) throw new Error(what);
}

const json = (path) => JSON.parse(readFileSync(path, "utf8"));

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
  check(SNAPSHOT.test(list.snapshot), `${list.snapshot} is no snapshot`);
  check(SNAPSHOT.test(list.oldest), `${list.oldest} is no snapshot`);
  check(
    list.oldest <= list.snapshot,
    `the list allows nothing older than ${list.oldest}, and is of ${list.snapshot}`,
  );
  return list;
}

export function make(snapshot, oldest, release, builds) {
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
  return dates({ form: 1, snapshot, oldest, release, architectures });
}

export function follows(next, published) {
  dates(next);
  if (published === undefined) return;
  dates(published);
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

const [verb, ...args] = process.argv.slice(2);
switch (`${verb}:${args.length}`) {
  case "make:4":
    process.stdout.write(`${JSON.stringify(make(...args), null, 2)}\n`);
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
  default:
    console.error("list.mjs: takes make, files, follows or changed");
    process.exit(2);
}
