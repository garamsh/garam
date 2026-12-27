import { describe, expect, it } from "vitest";

import { beginNumbers, joined, sendChallenge, showCode } from "./approval";
import {
  APPROVAL_LASTS,
  codeText,
  commitmentOf,
  compareTyped,
  numbersOf,
  offerHash,
  proofOf,
  readListedOffer,
  signOffer,
  triesOpen,
  type AsNew,
  type Tries,
  type Way,
} from "./approval-steps";
import { equalSecrets, fromBase64, toBase64, utf8 } from "./bytes";
import { deviceId, type Device } from "./device";
import { DeviceList } from "./device-list";
import { hashOf, sign, verify, VERSION, type Signed } from "./document";
import { signKeyDocument } from "./key-document";
import { generateDeviceKeys, publicKey } from "./keys";
import { reasonOf, vectors } from "./testing";

type ApprovalVectors = {
  account: string;
  offers: {
    name: string;
    by: "new" | "listed";
    approval: string;
    way: Way;
    kind: string;
    offer: Signed;
    refused?: string;
  }[];
  qr: {
    name: string;
    byNew: boolean;
    text: string;
    shown: Signed;
    scanning: Signed;
    proof: string;
    refused?: string;
  }[];
  numbers: {
    name: string;
    commitment: string;
    new: Signed;
    listed: Signed;
    first?: string;
    second?: string;
    refused?: string;
  }[];
  typed: { name: string; right: string; typed: string; refused?: string }[];
  tries: { name: string; wrong: number[]; at: number; refused?: string }[];
  joins: {
    name: string;
    own: Device;
    listed: Signed;
    entries: Signed[];
    refused?: string;
  }[];
};

const file = vectors<ApprovalVectors>("approvals.json");
const written = (given: Signed) =>
  JSON.parse(new TextDecoder().decode(fromBase64(given.document))) as {
    approval: string;
    device: Device;
  };

describe("approvals.json", () => {
  // The offer of a new device is read by a listed one, which a browser
  // is not.
  const listed = file.offers.filter((c) => c.by === "listed");

  it.each(listed)("offer: $name", async (c) => {
    // The vectors say which kind the new device is, and no more.
    const device = { kind: c.kind } as Device;
    const reason = await reasonOf(() =>
      readListedOffer(
        { account: file.account, device },
        { id: c.approval, way: c.way },
        c.offer,
      ),
    );
    expect(reason).toBe(c.refused ?? "");
  });

  it.each(file.numbers)("numbers: $name", async (c) => {
    const commitment = await commitmentOf(c.new);
    expect(commitment === c.commitment ? "" : "commit").toBe(c.refused ?? "");
    if (c.refused) return;
    expect(await numbersOf(c.new, c.listed)).toEqual({
      first: c.first,
      second: c.second,
    });
  });

  // What a browser does of a code is showing it, so these are the texts
  // and the proofs a new device makes and takes.
  const shown = file.qr.filter(
    (c) => c.byNew && (!c.refused || c.refused === "proof"),
  );

  it.each(shown)("code: $name", async (c) => {
    const bytes = fromBase64(c.text.slice(4));
    const secret = bytes.slice(17, 49);
    const hash = await offerHash(c.shown);
    expect(codeText(written(c.shown).approval, secret, hash)).toBe(c.text);
    const proof = await proofOf(secret, hash, c.scanning);
    expect(proof === c.proof ? "" : "proof").toBe(c.refused ?? "");
  });

  it.each(file.typed)("typed: $name", async (c) => {
    const tries: Tries = { wrong: [], until: 0 };
    const reason = await reasonOf(() =>
      compareTyped(c.right, c.typed, 1, tries),
    );
    expect(reason).toBe(c.refused ?? "");
    expect(tries.wrong).toEqual(c.refused ? [1] : []);
  });

  it.each(file.tries)("tries: $name", async (c) => {
    const tries: Tries = { wrong: [], until: 0 };
    for (const at of c.wrong) {
      await reasonOf(() => compareTyped("1", "2", at, tries));
    }
    expect(triesOpen(tries, c.at) ? "" : "tries").toBe(c.refused ?? "");
    // The fifth leaves nothing counted behind.
    if (c.refused) expect(tries.wrong).toEqual([]);
  });

  it.each(file.joins)("join: $name", async (c) => {
    const { approval } = written(c.listed);
    const sponsor = await readListedOffer(
      { account: file.account, device: c.own },
      { id: approval, way: "numbers" },
      c.listed,
    );
    const list = await DeviceList.read(file.account, c.entries);
    expect(await reasonOf(() => joined(list, sponsor))).toBe(c.refused ?? "");
  });
});

const account = "grn:example/iam/user/1000";
const now = 1_800_000_000_000;
const id = "AAECAwQFBgcICQoLDA0ODw";

async function actor(kind: string, role: string) {
  const identity = await generateDeviceKeys(now);
  const approval = await generateDeviceKeys(now);
  const identityKey = await publicKey(identity.identity);
  const deviceID = await deviceId(identityKey);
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
        device: deviceID,
        keys: [
          {
            key: await publicKey(identity.receiving[0].pair),
            number: 1,
            suites: [1, 2],
          },
        ],
        sequence: 1,
      },
      identity.identity.privateKey,
    ),
    kind,
    name: `${kind} ${role}`,
    role,
    suites: [1, 2],
  };
  return {
    id: deviceID,
    device,
    identity: identity.identity.privateKey,
    approval: approval.identity.privateKey,
  };
}

// A list of one PC, the offer it makes to add a browser, and the list
// once it did.
async function approved() {
  const pc = await actor("pc", "both");
  const browser = await actor("browser", "viewer");
  const entry = { account, at: now, v: VERSION, signer: pc.id };
  const first = await sign(
    "list-entry",
    { ...entry, device: pc.device, op: "add", sequence: 1 },
    pc.approval,
  );
  const list = await DeviceList.read(account, [first]);
  const listedOffer = (way: Way, other: object = {}, key = pc.identity) =>
    sign(
      "approval-offer",
      {
        account,
        adds: "browser",
        approval: id,
        at: now,
        device: pc.device,
        list: { ...list.newest, id: list.id },
        random: toBase64(new Uint8Array(32)),
        v: VERSION,
        way,
        ...other,
      },
      key,
    );
  const add = async () => {
    const second = await sign(
      "list-entry",
      {
        ...entry,
        device: browser.device,
        op: "add",
        previous: list.newest.hash,
        sequence: 2,
      },
      pc.approval,
    );
    return list.take(second);
  };
  const as: AsNew = {
    account,
    device: browser.device,
    identity: browser.identity,
  };
  return { as, pc, entry, first, listedOffer, add };
}

const open = (): Tries => ({ wrong: [], until: 0 });

describe("the listed device's offer", () => {
  const read = async (given: Signed, as: AsNew) =>
    reasonOf(() => readListedOffer(as, { id, way: "qr" }, given));

  it("is of this account, approval and way", async () => {
    const { as, listedOffer } = await approved();
    expect(await read(await listedOffer("qr"), as)).toBe("");
    for (const other of [
      { account: `${account}0` },
      { approval: "AAAAAAAAAAAAAAAAAAAAAA" },
      { way: "numbers" },
    ]) {
      expect(await read(await listedOffer("qr", other), as)).toBe("offer");
    }
  });

  it("is signed by the device it names, which holds the rules", async () => {
    const { as, pc, listedOffer } = await approved();
    const forged = await listedOffer("qr", {}, as.identity);
    expect(await read(forged, as)).toBe("offer");
    const device = { ...pc.device, role: "guest" };
    expect(await read(await listedOffer("qr", { device }), as)).toBe("device");
  });
});

describe("the two numbers", () => {
  it("have six digits, zeros in front included", async () => {
    const given = (text: string): Signed => ({
      document: toBase64(utf8(text)),
      signature: "",
    });
    const all: string[] = [];
    for (let i = 0; i < 100; i++) {
      const { first, second } = await numbersOf(given(`${i}`), given("x"));
      all.push(first, second);
    }
    expect(all.every((n) => /^[0-9]{6}$/.test(n))).toBe(true);
    expect(all.some((n) => n.startsWith("0"))).toBe(true);
  });
});

describe("the list an approval ends in", () => {
  async function sponsorOf(approval: Awaited<ReturnType<typeof approved>>) {
    const offer = await approval.listedOffer("qr");
    return readListedOffer(approval.as, { id, way: "qr" }, offer);
  }

  it("may hold other entries between the place and this one", async () => {
    const approval = await approved();
    const { as, pc, entry } = approval;
    const phone = await actor("phone", "viewer");
    const change = async (
      list: DeviceList,
      more: object,
    ): Promise<DeviceList> =>
      list.take(
        await sign(
          "list-entry",
          {
            ...entry,
            previous: list.newest.hash,
            sequence: list.entries.length + 1,
            ...more,
          },
          pc.approval,
        ),
      );
    const sponsor = await sponsorOf(approval);
    const first = await DeviceList.read(approval.as.account, [approval.first]);
    const without = await change(first, { device: phone.device, op: "add" });
    const removed = await change(without, { device: phone.id, op: "remove" });
    const added = await change(removed, { device: as.device, op: "add" });
    const another = await actor("phone", "viewer");
    const later = await change(added, { device: another.device, op: "add" });
    // The entry that added the browser, which is not the newest.
    const own = fromBase64(added.entries.at(-1)!.document);
    expect(await joined(later, sponsor)).toBe(await hashOf("list-entry", own));
  });

  it("does not count an entry from before the place", async () => {
    const approval = await approved();
    const list = await approval.add();
    const offer = await approval.listedOffer("qr", {
      list: { ...list.newest, id: list.id },
    });
    const late = await readListedOffer(approval.as, { id, way: "qr" }, offer);
    expect(await reasonOf(() => joined(list, late))).toBe("approval_list");
  });
});

describe("an approval by numbers", () => {
  it("goes to the list the listed device added this one to", async () => {
    const { as, listedOffer, add } = await approved();
    const begun = await beginNumbers(as, id, now, open());
    const listed = await listedOffer("numbers");
    const shown = await begun.offer(listed, now + 1);
    expect(begun.commitment).toBe(await commitmentOf(shown.own));
    await verify("approval-offer", shown.own, as.device.identityKey);
    const { first, second } = await numbersOf(shown.own, listed);
    expect(shown.first).toBe(first);
    const sponsor = shown.typed(second, now + 2, open());
    expect(await reasonOf(async () => joined(await add(), sponsor))).toBe("");
  });

  it("takes each step once and in time", async () => {
    const { as, listedOffer } = await approved();
    const listed = await listedOffer("numbers");
    const late = await beginNumbers(as, id, now, open());
    expect(await reasonOf(() => late.offer(listed, now + APPROVAL_LASTS))).toBe(
      "ended",
    );
    const early = await beginNumbers(as, id, now, open());
    expect(await reasonOf(() => early.offer(listed, now - 1))).toBe("ended");

    const begun = await beginNumbers(as, id, now, open());
    const shown = await begun.offer(listed, now + 1);
    expect(await reasonOf(() => begun.offer(listed, now + 1))).toBe("ended");
    const { second } = await numbersOf(shown.own, listed);
    const tries = open();
    const wrong = second === "000000" ? "000001" : "000000";
    expect(await reasonOf(() => shown.typed(wrong, now + 2, tries))).toBe(
      "number",
    );
    expect(tries.wrong).toEqual([now + 2]);
    expect(await reasonOf(() => shown.typed(second, now + 3, tries))).toBe(
      "ended",
    );
  });

  it("is not taken while too many numbers were wrong", async () => {
    const { as, listedOffer } = await approved();
    const shut: Tries = { wrong: [], until: now + 1000 };
    expect(await reasonOf(() => beginNumbers(as, id, now, shut))).toBe("tries");
    const listed = await listedOffer("numbers");
    const begun = await beginNumbers(as, id, now, open());
    const shown = await begun.offer(listed, now + 1);
    const { second } = await numbersOf(shown.own, listed);
    expect(await reasonOf(() => shown.typed(second, now + 2, shut))).toBe(
      "tries",
    );
  });
});

describe("an approval by a code", () => {
  it("takes the offer whose proof is by its secret", async () => {
    const { as, listedOffer, add } = await approved();
    const showing = await showCode(as, id, now);
    const secret = fromBase64(showing.code.slice(4)).slice(17, 49);
    const listed = await listedOffer("qr");
    const hash = await offerHash(showing.own);
    const proof = await proofOf(secret, hash, listed);
    const sponsor = await showing.offer(listed, proof, now + 1);
    expect(await reasonOf(async () => joined(await add(), sponsor))).toBe("");
    expect(await reasonOf(() => showing.offer(listed, proof, now + 2))).toBe(
      "ended",
    );
  });

  it("refuses another proof, and is over with it", async () => {
    const { as, listedOffer } = await approved();
    const showing = await showCode(as, id, now);
    const secret = fromBase64(showing.code.slice(4)).slice(17, 49);
    const listed = await listedOffer("qr");
    const hash = await offerHash(showing.own);
    const good = await proofOf(secret, hash, listed);
    secret[0] ^= 1;
    const bad = await proofOf(secret, hash, listed);
    expect(await reasonOf(() => showing.offer(listed, bad, now + 1))).toBe(
      "proof",
    );
    expect(await reasonOf(() => showing.offer(listed, good, now + 2))).toBe(
      "ended",
    );
  });

  it("draws a secret and a random value each time", async () => {
    const { as } = await approved();
    const one = await showCode(as, id, now);
    const two = await showCode(as, id, now);
    const secretOf = (code: string) =>
      toBase64(fromBase64(code.slice(4)).slice(17, 49));
    expect(secretOf(one.code)).not.toBe(secretOf(two.code));
    const approval = { id, way: "qr" } as const;
    const a = await signOffer(as, approval, now);
    const b = await signOffer(as, approval, now);
    expect(a.document).not.toBe(b.document);
  });
});

it("signs no offer of an approval whose ID is not 16 bytes", async () => {
  const { as } = await approved();
  for (const short of ["", "a", `${id}A`]) {
    expect(await reasonOf(() => showCode(as, short, now))).toBe("form");
    expect(await reasonOf(() => beginNumbers(as, short, now, open()))).toBe(
      "form",
    );
  }
});

it("compares secrets by every byte and by length", () => {
  const a = new Uint8Array([1, 2, 3]);
  expect(equalSecrets(a, new Uint8Array([1, 2, 3]))).toBe(true);
  expect(equalSecrets(a, new Uint8Array([1, 2, 4]))).toBe(false);
  expect(equalSecrets(a, new Uint8Array([0, 2, 3]))).toBe(false);
  expect(equalSecrets(a, new Uint8Array([1, 2]))).toBe(false);
  expect(equalSecrets(a, new Uint8Array([1, 2, 3, 0]))).toBe(false);
});

type SendVectors = {
  name: string;
  send: Parameters<typeof sendChallenge>[0];
  challenge: string;
}[];

describe("send-approvals.json", () => {
  const sends = vectors<SendVectors>("send-approvals.json");

  // The host checks what a passkey signed; a browser asks for the
  // signature over the challenge and no more.
  it.each(sends)("challenge: $name", async (c) => {
    expect(await sendChallenge(c.send)).toBe(c.challenge);
  });
});
