// The other way round than envelope.test.ts, which opens what Go
// sealed: this writes envelopes in the form of envelopes.json, and
// `make test` has lib/remote open them.
import { mkdirSync, writeFileSync } from "node:fs";
import { expect, it } from "vitest";

import { fromBase64, toBase64, utf8 } from "./bytes";
import { deviceId, type Device } from "./device";
import { DeviceList, signLeaving } from "./device-list";
import { encode, hashOf, input, sign, VERSION } from "./document";
import {
  chooseKey,
  nextAt,
  openEnvelope,
  readHead,
  sealEnvelope,
  until,
  type Unsealed,
} from "./envelope";
import { open, p256, suite2, x25519 } from "./hpke";
import { readKeyDocument, signKeyDocument } from "./key-document";
import { generateDeviceKeys, publicKey } from "./keys";
import { reasonOf } from "./testing";
import { MAX_WORD, newWord, writeWord, type Class, type Word } from "./word";

const account = "grn:example/iam/user/1000";
const now = 1_800_000_000_000;

async function actor(kind: string, role: string, suites: number[]) {
  const identity = await generateDeviceKeys(now);
  const approval = await generateDeviceKeys(now);
  // lib/remote is handed these private keys to open what was sealed to
  // the device: one of each suite it takes.
  const keys = [];
  const secrets: Record<number, string> = {};
  for (const suite of suites) {
    const { algorithm } = suite === 2 ? p256 : x25519;
    const pair = (await crypto.subtle.generateKey(algorithm, true, [
      "deriveBits",
    ])) as CryptoKeyPair;
    const number: number = keys.length + 1;
    keys.push({ key: await publicKey(pair), number, suites: [suite] });
    const jwk = await crypto.subtle.exportKey("jwk", pair.privateKey);
    secrets[number] = jwk.d!;
  }
  const identityKey = await publicKey(identity.identity);
  const id = await deviceId(identityKey);
  const device: Device = {
    ...(kind !== "browser" && {
      approvalKey: {
        alg: "p256",
        key: await publicKey(approval.identity),
      },
    }),
    identityKey,
    keyDocument: await signKeyDocument(
      {
        account,
        at: now,
        device: id,
        keys,
        sequence: 1,
      },
      identity.identity.privateKey,
    ),
    kind,
    name: `${kind} ${role}`,
    role,
    suites,
  };
  return {
    id,
    device,
    identity: identity.identity.privateKey,
    approval: approval.identity.privateKey,
    secrets,
  };
}

it("writes envelopes for lib/remote to open", async () => {
  const pc = await actor("pc", "both", [1, 2]);
  const laptop = await actor("pc", "host", [1, 2]);
  const browser = await actor("browser", "viewer", [2]);

  const entries = [];
  let list: DeviceList | undefined;
  for (const one of [pc, laptop, browser]) {
    const entry = await sign(
      "list-entry",
      {
        account,
        at: now,
        device: one.device,
        op: "add",
        previous: list?.newest.hash,
        sequence: entries.length + 1,
        signer: pc.id,
        v: VERSION,
      },
      pc.approval,
    );
    entries.push(entry);
    list = await DeviceList.read(account, entries);
  }

  const cases: object[] = [];
  async function add(to: typeof pc, kind: Class, word: Word) {
    const owner = {
      id: to.id,
      identityKey: to.device.identityKey,
      suites: to.device.suites,
    };
    const newest = await readKeyDocument(to.device.keyDocument, account, owner);
    const key = chooseKey(to.device, newest);
    const unsealed: Unsealed = {
      account,
      at: now,
      class: kind,
      from: browser.id,
      key: key.number,
      list: list!.newest.hash,
      number: 1,
      suite: 2,
      to: to.id,
      until: until(kind, now),
    };
    const body = writeWord(word);
    const envelope = await sealEnvelope(
      unsealed,
      body,
      key.key,
      browser.identity,
    );
    cases.push({
      name: `${word.word} to ${to.device.name}, ${body.length} bytes`,
      to: to.id,
      now,
      envelope,
      word: new TextDecoder().decode(body),
    });
  }

  await add(pc, "live", newWord("view.get", { after: 3 }));
  await add(pc, "latest", newWord("opened"));
  const write = (text: string) =>
    newWord("chat.write", { bot: "b1", text, writtenAt: now });
  await add(laptop, "kept", write('안녕 "\\\n\u{1f4f1}'));
  const rest = MAX_WORD - writeWord(write("")).length;
  for (const length of [1000, 4000, rest]) {
    await add(laptop, "kept", write("a".repeat(length)));
  }

  mkdirSync("build", { recursive: true });
  writeFileSync(
    "build/sealed.json",
    JSON.stringify({
      account,
      keys: Object.fromEntries(
        [pc, laptop, browser].map((one) => [one.id, one.secrets]),
      ),
      entries,
      leaving: await signLeaving(
        account,
        browser.id,
        // The entry that added the browser.
        await hashOf("list-entry", fromBase64(entries[2].document)),
        browser.identity,
      ),
      cases,
    }),
  );
  expect(cases).toHaveLength(6);
});

// A head that says one hash for every hash a head has.
const hashed = toBase64(new Uint8Array(32));

const headOf = (): Unsealed => ({
  account,
  at: now,
  class: "live",
  from: hashed,
  key: 1,
  list: hashed,
  number: 1,
  suite: 2,
  to: hashed,
  until: now + 1,
});

it("refuses a word over the size of a body, and another suite", async () => {
  const { identity, receiving } = await generateDeviceKeys(now);
  const key = await publicKey(receiving[0].pair);
  const unsealed = headOf();
  const sealing = (head: Unsealed, length: number) => () =>
    sealEnvelope(head, utf8("a".repeat(length)), key, identity.privateKey);
  expect(await reasonOf(sealing(unsealed, MAX_WORD))).toBe("");
  expect(await reasonOf(sealing(unsealed, MAX_WORD + 1))).toBe("size");
  expect(await reasonOf(sealing({ ...unsealed, suite: 1 }, 1))).toBe("suite");
});

it("seals a head that was read by the members a head has", async () => {
  const { identity, receiving } = await generateDeviceKeys(now);
  const key = await publicKey(receiving[0].pair);
  const seal = (head: Unsealed) =>
    sealEnvelope(head, utf8("again"), key, identity.privateKey);
  const first = readHead((await seal(headOf())).head);
  const again = await seal(first);
  const { enc, ciphertextHash, ...bare } = readHead(again.head);
  expect(ciphertextHash).not.toBe(first.ciphertextHash);
  // What a recipient derives from the head has to open it.
  const opened = await open(
    suite2,
    receiving[0].pair,
    fromBase64(enc),
    input("seal", encode(bare)),
    fromBase64(again.ciphertext),
  );
  expect(opened.length).toBeGreaterThan(0);
});

it("seals nothing to a key that gives no shared secret", async () => {
  const { identity } = await generateDeviceKeys(now);
  const off = new Uint8Array(65);
  off[0] = 4;
  const seal = () =>
    sealEnvelope(headOf(), utf8("a"), toBase64(off), identity.privateKey);
  expect(await reasonOf(seal)).toBe("suite");
});

it("refuses to seal to a device that does not take suite 2", async () => {
  const phone = await actor("phone", "viewer", [1]);
  const newest = await readKeyDocument(phone.device.keyDocument, account, {
    id: phone.id,
    identityKey: phone.device.identityKey,
    suites: [1],
  });
  expect(await reasonOf(() => chooseKey(phone.device, newest))).toBe("suite");
});

it("refuses to open as a device that is not listed", async () => {
  const pc = await actor("pc", "both", [1, 2]);
  const other = await actor("pc", "host", [1, 2]);
  const entry = await sign(
    "list-entry",
    {
      account,
      at: now,
      device: pc.device,
      op: "add",
      sequence: 1,
      signer: pc.id,
      v: VERSION,
    },
    pc.approval,
  );
  const list = await DeviceList.read(account, [entry]);
  const envelope = await sealEnvelope(
    {
      account,
      at: now,
      class: "live",
      from: pc.id,
      key: 1,
      list: list.newest.hash,
      number: 1,
      suite: 2,
      to: other.id,
      until: now + 1,
    },
    writeWord(newWord("ack")),
    await publicKey(
      await generateDeviceKeys(now).then((k) => k.receiving[0].pair),
    ),
    pc.identity,
  );
  const opening = () =>
    openEnvelope(
      {
        account,
        self: other.id,
        list,
        key: () => undefined,
        numbers: () => undefined,
      },
      envelope,
      now,
    );
  expect(await reasonOf(opening)).toBe("recipient");
});

it("counts the next time on from the last", () => {
  expect(nextAt(0, now)).toEqual({ at: now, again: false });
  expect(nextAt(now, now)).toEqual({ at: now + 1, again: false });
  expect(nextAt(now + 300_000, now)).toEqual({
    at: now + 300_001,
    again: false,
  });
  expect(nextAt(now + 300_001, now)).toEqual({ at: now, again: true });
});
