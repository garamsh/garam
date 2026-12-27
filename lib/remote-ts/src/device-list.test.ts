import { describe, expect, it } from "vitest";

import { deviceId, type Device } from "./device";
import { DeviceList, signClaim, signLeaving } from "./device-list";
import { verify, type Signed } from "./document";
import { nextKeyDocument, signKeyDocument } from "./key-document";
import { generateDeviceKeys, publicKey } from "./keys";
import { reasonOf, vectors } from "./testing";

type ListVectors = {
  account: string;
  cases: {
    name: string;
    entries: Signed[];
    refused?: string;
    id: string;
    newest: string;
    devices: string[];
  }[];
  after: {
    name: string;
    last: string;
    entries: Signed[];
    refused?: string;
  }[];
};

describe("list.json", () => {
  const file = vectors<ListVectors>("list.json");

  it.each(file.cases)("$name", async (c) => {
    // The entries are taken in order, and the last one alone may be
    // refused. What was refused changes nothing.
    const taken = c.refused ? c.entries.slice(0, -1) : c.entries;
    let list: DeviceList | undefined;
    if (taken.length > 0) list = await DeviceList.read(file.account, taken);
    if (c.refused) {
      const last = c.entries[c.entries.length - 1];
      const reason = await reasonOf(() =>
        list ? list.take(last) : DeviceList.read(file.account, [last]),
      );
      expect(reason).toBe(c.refused);
    }
    if (list) {
      expect(list.id).toBe(c.id);
      expect(list.newest.hash).toBe(c.newest);
      expect(list.devices).toEqual(c.devices);
    }
  });

  it.each(file.after)("after $name", async (c) => {
    const list = await DeviceList.read(file.account, c.entries);
    expect(await reasonOf(() => list.goesOnFrom(c.last))).toBe(c.refused ?? "");
  });
});

type LeavingVectors = {
  account: string;
  entries: Signed[];
  cases: {
    name: string;
    leaving: Signed;
    device: string;
    refused?: string;
  }[];
};

describe("leaving.json", () => {
  const file = vectors<LeavingVectors>("leaving.json");

  it.each(file.cases)("$name", async (c) => {
    const list = await DeviceList.read(file.account, file.entries);
    let after = list;
    const reason = await reasonOf(async () => {
      after = await list.leave(c.leaving);
    });
    expect(reason).toBe(c.refused ?? "");
    expect(after.left(c.device)).toBe(!c.refused);
    expect(after.reachable(c.device) !== undefined).toBe(
      Boolean(c.refused) && list.device(c.device) !== undefined,
    );
    expect(list.left(c.device)).toBe(false);
  });
});

type KeyVectors = {
  account: string;
  device: Device;
  cases: {
    name: string;
    held: Signed;
    next: Signed;
    refused?: string;
    sequence?: number;
  }[];
};

describe("key-documents.json", () => {
  const file = vectors<KeyVectors>("key-documents.json");

  it.each(file.cases)("$name", async (c) => {
    const owner = {
      ...file.device,
      id: await deviceId(file.device.identityKey),
    };
    let sequence: number | undefined;
    const reason = await reasonOf(async () => {
      sequence = (await nextKeyDocument(c.held, c.next, file.account, owner))
        .sequence;
    });
    expect(reason).toBe(c.refused ?? "");
    if (!c.refused) expect(sequence).toBe(c.sequence);
  });
});

type SessionVectors = {
  account: string;
  cases: {
    name: string;
    session: string;
    claim: Signed;
    refused?: string;
  }[];
};

// A relay reads a claim, so of sessions.json only what a device writes
// is checked: the bytes of the claim that is taken.
describe("what a browser signs", () => {
  it("writes the claim of sessions.json", async () => {
    const file = vectors<SessionVectors>("sessions.json");
    const taken = file.cases.find((c) => !c.refused)!;
    const given = JSON.parse(atob(taken.claim.document)) as {
      at: number;
      device: string;
    };
    const { identity } = await generateDeviceKeys();
    const claim = await signClaim(
      file.account,
      given.at,
      given.device,
      taken.session,
      identity.privateKey,
    );
    expect(claim.document).toBe(taken.claim.document);
    await verify("session", claim, await publicKey(identity));
  });

  it("has keys that cannot be read", async () => {
    const keys = await generateDeviceKeys();
    for (const pair of [keys.identity, keys.receiving]) {
      expect(pair.privateKey.extractable).toBe(false);
      await expect(
        crypto.subtle.exportKey("pkcs8", pair.privateKey),
      ).rejects.toThrow();
    }
  });

  it("signs a key document and a leaving that the reader takes", async () => {
    const keys = await generateDeviceKeys();
    const identityKey = await publicKey(keys.identity);
    const id = await deviceId(identityKey);
    const receiving = await publicKey(keys.receiving);
    const at = 1_800_000_000_000;
    const make = (sequence: number) =>
      signKeyDocument(
        {
          account: "account",
          at,
          device: id,
          keys: [{ key: receiving, number: 1, suites: [2] }],
          sequence,
        },
        keys.identity.privateKey,
      );
    const d = await nextKeyDocument(await make(1), await make(2), "account", {
      id,
      identityKey,
      suites: [2],
    });
    expect(d.sequence).toBe(2);
    const leaving = await signLeaving(
      "account",
      id,
      id,
      keys.identity.privateKey,
    );
    await verify("leaving", leaving, identityKey);
  });
});
