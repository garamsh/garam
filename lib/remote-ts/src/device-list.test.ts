import { afterEach, describe, expect, it, vi } from "vitest";

import { fromBase64, toBase64 } from "./bytes";
import { checkDevice, deviceId, type Device } from "./device";
import { DeviceList, signClaim, signLeaving } from "./device-list";
import { sign, verify, VERSION, type Signed } from "./document";
import {
  nextKeyDocument,
  readKeyDocument,
  signKeyDocument,
} from "./key-document";
import { generateDeviceKeys, generateReceivingKey, publicKey } from "./keys";
import { hostKeys, reasonOf, vectors } from "./testing";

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
    const { identity } = await generateDeviceKeys(0);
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
    const keys = await generateDeviceKeys(0);
    for (const pair of [keys.identity, keys.receiving[0].pair]) {
      expect(pair.privateKey.extractable).toBe(false);
      await expect(
        crypto.subtle.exportKey("pkcs8", pair.privateKey),
      ).rejects.toThrow();
    }
  });

  it("numbers a new receiving key, which cannot be read", async () => {
    const next = await generateReceivingKey(2, 5);
    expect(next).toMatchObject({ number: 2, madeAt: 5 });
    expect(next.pair.privateKey.extractable).toBe(false);
    const { receiving } = await generateDeviceKeys(5);
    expect(receiving).toMatchObject([{ number: 1, madeAt: 5 }]);
  });

  it("signs a key document and a leaving that the reader takes", async () => {
    const keys = await generateDeviceKeys(0);
    const identityKey = await publicKey(keys.identity);
    const id = await deviceId(identityKey);
    const receiving = await publicKey(keys.receiving[0].pair);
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

describe("what no vector holds", () => {
  afterEach(() => vi.restoreAllMocks());

  it("refuses a list without entries", async () => {
    expect(await reasonOf(() => DeviceList.read("a", []))).toBe("first");
  });

  it("refuses an identity key that is no point", async () => {
    const { identity, receiving } = await generateDeviceKeys(0);
    const owner = {
      id: await deviceId(await publicKey(identity)),
      identityKey: await publicKey(identity),
      suites: [2],
    };
    const browser: Device = {
      identityKey: owner.identityKey,
      keyDocument: await signKeyDocument(
        {
          account: "a",
          at: 0,
          device: owner.id,
          keys: [
            { key: await publicKey(receiving[0].pair), number: 1, suites: [2] },
          ],
          sequence: 1,
        },
        identity.privateKey,
      ),
      kind: "browser",
      name: "Firefox",
      role: "viewer",
      suites: [2],
    };
    await checkDevice(browser, "a");
    const off = { ...browser, identityKey: toBase64(new Uint8Array(65)) };
    expect(await reasonOf(() => checkDevice(off, "a"))).toBe("device");
  });

  // As with an engine that reads whatever it is given: it takes the
  // passkey and writes it again as it was.
  it("refuses a passkey that is no point, whatever the engine says", async () => {
    const { identity, receiving } = await generateDeviceKeys(0);
    const identityKey = await publicKey(identity);
    const id = await deviceId(identityKey);
    const passkey = new Uint8Array(
      await crypto.subtle.exportKey("spki", identity.publicKey),
    );
    const off = passkey.slice();
    off[90] ^= 1;
    const browser = async (key: Uint8Array): Promise<Device> => ({
      approvalKey: {
        alg: "webauthn-es256",
        key: toBase64(key),
        credential: "AQ",
        origin: "https://chat.example",
        rpId: "chat.example",
      },
      identityKey,
      keyDocument: await signKeyDocument(
        {
          account: "a",
          at: 0,
          device: id,
          keys: [
            { key: await publicKey(receiving[0].pair), number: 1, suites: [2] },
          ],
          sequence: 1,
        },
        identity.privateKey,
      ),
      kind: "browser",
      name: "Firefox",
      role: "viewer",
      suites: [2],
    });
    const good = await browser(passkey);
    await checkDevice(good, "a");

    const real = crypto.subtle.importKey.bind(crypto.subtle);
    vi.spyOn(crypto.subtle, "importKey").mockImplementation(((...args) =>
      (args[0] as string) === "spki"
        ? Promise.resolve({} as CryptoKey)
        : real(...(args as Parameters<typeof real>))) as typeof real);
    vi.spyOn(crypto.subtle, "exportKey").mockImplementation((async (
      format: string,
    ) =>
      format === "spki" ? off.slice().buffer : new ArrayBuffer(65)) as never);
    const refused = {
      ...good,
      approvalKey: { ...good.approvalKey!, key: toBase64(off) },
    };
    expect(await reasonOf(() => checkDevice(refused, "a"))).toBe("device");
  });
});

describe("a receiving key that is not of its suite", () => {
  it("is refused", async () => {
    const { identity, receiving } = await generateDeviceKeys(0);
    const identityKey = await publicKey(identity);
    const id = await deviceId(identityKey);
    const point = fromBase64(await publicKey(receiving[0].pair));
    const owner = { id, identityKey, suites: [] };
    const read = async (key: Uint8Array, suites: number[]) => {
      const signed = await signKeyDocument(
        {
          account: "a",
          at: 0,
          device: id,
          keys: [{ key: toBase64(key), number: 1, suites }],
          sequence: 1,
        },
        identity.privateKey,
      );
      return reasonOf(() => readKeyDocument(signed, "a", owner));
    };
    expect(await read(point, [2])).toBe("");
    expect(await read(point.slice(0, 33), [2])).toBe("device");
    expect(await read(new Uint8Array(32), [2])).toBe("device");
    expect(await read(new Uint8Array(65), [2])).toBe("device");
    const off = new Uint8Array(65);
    off[0] = 4;
    expect(await read(off, [2])).toBe("device");
    // The hybrid form is 65 bytes too, and is no form of the documents.
    const hybrid = point.slice();
    hybrid[0] = 6 + (point[64] & 1);
    expect(await read(hybrid, [2])).toBe("device");
    expect(await read(new Uint8Array(32), [1])).toBe("");
    expect(await read(point, [1])).toBe("device");
    expect(await read(point, [1, 2])).toBe("device");
  });
});

describe("a browser without X25519", () => {
  afterEach(() => vi.restoreAllMocks());

  it("reads a host's key document", async () => {
    const { identity, receiving } = await generateDeviceKeys(0);
    const identityKey = await publicKey(identity);
    const id = await deviceId(identityKey);
    const signed = await signKeyDocument(
      {
        account: "a",
        at: 0,
        device: id,
        keys: await hostKeys(receiving[0].pair),
        sequence: 1,
      },
      identity.privateKey,
    );
    const real = crypto.subtle.importKey.bind(crypto.subtle);
    vi.spyOn(crypto.subtle, "importKey").mockImplementation(((...args) => {
      const algorithm = args[2] as string | { name: string };
      if (
        algorithm === "X25519" ||
        JSON.stringify(algorithm).includes("X25519")
      )
        throw new DOMException("Unrecognized name.", "NotSupportedError");
      return real(...(args as Parameters<typeof real>));
    }) as typeof crypto.subtle.importKey);
    const owner = { id, identityKey, suites: [1, 2] };
    const d = await readKeyDocument(signed, "a", owner);
    expect(d.keys).toHaveLength(2);
  });
});

describe("an entry of an unknown op", () => {
  it("is refused beside the add that is taken", async () => {
    const { identity, receiving } = await generateDeviceKeys(0);
    const approval = await generateDeviceKeys(0);
    const identityKey = await publicKey(identity);
    const id = await deviceId(identityKey);
    const host: Device = {
      approvalKey: { alg: "p256", key: await publicKey(approval.identity) },
      identityKey,
      keyDocument: await signKeyDocument(
        {
          account: "a",
          at: 0,
          device: id,
          keys: await hostKeys(receiving[0].pair),
          sequence: 1,
        },
        identity.privateKey,
      ),
      kind: "pc",
      name: "PC",
      role: "host",
      suites: [1, 2],
    };
    const first = await sign(
      "list-entry",
      {
        account: "a",
        at: 0,
        device: host,
        op: "add",
        sequence: 1,
        signer: id,
        v: VERSION,
      },
      approval.identity.privateKey,
    );
    const list = await DeviceList.read("a", [first]);
    const next = await sign(
      "list-entry",
      {
        account: "a",
        at: 0,
        device: id,
        op: "rename",
        previous: list.newest.hash,
        sequence: 2,
        signer: id,
        v: VERSION,
      },
      approval.identity.privateKey,
    );
    expect(await reasonOf(() => list.take(next))).toBe("form");
  });
});
