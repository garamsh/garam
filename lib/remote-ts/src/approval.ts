// A browser being approved (spec 6): the new device's part alone. A
// browser approves no device, and it shows a code or two numbers but
// scans none.
//
// An approval is a row of steps. Each step is given by the one before,
// is taken once and within two minutes, and with any refusal the
// approval is over. The listed device's offer comes out only at the end,
// as a sponsor.
import { concat, fromBase64, same, toBase64, type Bytes } from "./bytes";
import { checkDevice, device, deviceId, type Device } from "./device";
import type { DeviceList } from "./device-list";
import {
  decode,
  encode,
  hashOf,
  input,
  sign,
  verify,
  VERSION,
  type Signed,
} from "./document";
import { refuse } from "./refusal";
import { any, hash, int, obj, opt, str, type Of } from "./shape";

/** How long an approval is open, by each device's own clock. */
export const APPROVAL_LASTS = 2 * 60 * 1000;

const HOUR = 60 * 60 * 1000;
const WRONG_IN_AN_HOUR = 5;

/** How the two devices of an approval check each other. */
export type Way = "qr" | "numbers";

const place = obj({ hash, id: hash, sequence: int });

const offer = obj({
  account: str,
  adds: opt(str),
  approval: str,
  at: int,
  device: any,
  list: opt(place),
  random: hash,
  v: int,
  way: str,
});

/** The new device, which this browser is. */
export type AsNew = {
  account: string;
  device: Device;
  /** The private identity key. */
  identity: CryptoKey;
};

/** An approval as this browser knows it. */
export type Approval = { id: string; way: Way };

/** The browser's own signed offer, with a random value of its own. */
export function signOffer(
  as: AsNew,
  approval: Approval,
  now: number,
): Promise<Signed> {
  return sign(
    "approval-offer",
    {
      account: as.account,
      approval: approval.id,
      at: now,
      device: as.device,
      random: toBase64(crypto.getRandomValues(new Uint8Array(32))),
      v: VERSION,
      way: approval.way,
    },
    as.identity,
  );
}

/**
 * The listed device that was checked. Once the person confirmed it,
 * `joined` checks the list by it.
 */
export type Sponsor = {
  own: Device;
  device: Device;
  /** Where the list stood as the listed device made its offer. */
  list: Of<typeof place>;
};

/**
 * Reads the listed device's offer, for a new device of the kind of
 * `own`.
 */
export async function readListedOffer(
  as: { account: string; device: Device },
  approval: Approval,
  given: Signed,
): Promise<Sponsor> {
  const o = decode(fromBase64(given.document), offer);
  if (
    o.account !== as.account ||
    o.approval !== approval.id ||
    o.way !== approval.way
  ) {
    refuse("offer");
  }
  const listed = device(o.device);
  try {
    await verify("approval-offer", given, listed.identityKey);
  } catch {
    refuse("offer");
  }
  await checkDevice(listed, as.account);
  if (!o.adds || !o.list || listed.kind === "browser") return refuse("offer");
  if (o.adds !== as.device.kind) refuse("kind");
  return { own: as.device, device: listed, list: o.list };
}

/** The hash of an offer, as the other steps name it. */
export function offerHash(given: Signed): Promise<string> {
  return hashOf("approval-offer", fromBase64(given.document));
}

/** The hash the new device gives before its offer, by numbers. */
export function commitmentOf(own: Signed): Promise<string> {
  return hashOf("approval-commit", fromBase64(own.document));
}

// Six digits of 8 bytes read as one number, without BigInt literals.
function digits(bytes: Uint8Array): string {
  let n = 0;
  for (const byte of bytes) n = (n * 256 + byte) % 1_000_000;
  return String(n).padStart(6, "0");
}

/**
 * The two numbers of six digits: the new device shows the first one, and
 * the listed one the second once the first was typed right.
 */
export async function numbersOf(
  own: Signed,
  listed: Signed,
): Promise<{ first: string; second: string }> {
  const n = fromBase64(
    await hashOf(
      "approval-numbers",
      fromBase64(await offerHash(own)),
      fromBase64(await offerHash(listed)),
    ),
  );
  return { first: digits(n.slice(0, 8)), second: digits(n.slice(8, 16)) };
}

/**
 * The wrong numbers typed on a device. One is kept for a device across
 * its approvals and restarts.
 */
export type Tries = {
  /** When each of the latest wrong ones was typed. */
  wrong: number[];
  /** When approvals by numbers are taken again. */
  until: number;
};

/** Whether an approval by numbers may go on. */
export function triesOpen(tries: Tries, now: number): boolean {
  return now >= tries.until;
}

/**
 * Refuses a number other than the right one and counts it, with
 * `number`.
 */
export function compareTyped(
  right: string,
  typed: string,
  now: number,
  tries: Tries,
): void {
  if (typed !== right) {
    wrong(tries, now);
    refuse("number");
  }
}

// The fifth wrong number within an hour ends approvals by numbers for an
// hour.
function wrong(tries: Tries, now: number): void {
  tries.wrong = tries.wrong.filter((at) => now - at < HOUR);
  tries.wrong.push(now);
  if (tries.wrong.length >= WRONG_IN_AN_HOUR) {
    tries.wrong = [];
    tries.until = now + HOUR;
  }
}

// The steps of one approval, each of which is taken once and in time.
function steps(began: number): (n: number, now: number) => void {
  let taken = 0;
  return (n, now) => {
    const open = now >= began && now - began < APPROVAL_LASTS;
    if (taken !== n || !open) refuse("ended");
    taken++;
  };
}

/** A browser that waits for the person to type the second number. */
export type Typing = {
  /**
   * Takes the number the person typed. `tries` is stored before the
   * answer is shown.
   */
  typed(number: string, now: number, tries: Tries): Sponsor;
};

/**
 * Begins the approval `id` by two numbers. The commitment alone is given
 * to garam.
 */
export async function beginNumbers(
  as: AsNew,
  id: string,
  now: number,
  tries: Tries,
) {
  if (!triesOpen(tries, now)) refuse("tries");
  const approval: Approval = { id, way: "numbers" };
  const own = await signOffer(as, approval, now);
  const step = steps(now);
  return {
    commitment: await commitmentOf(own),
    /**
     * Takes the listed device's offer. Only then is `own` given to
     * garam, and `first` shown.
     */
    async offer(listed: Signed, at: number) {
      step(0, at);
      const sponsor = await readListedOffer(as, approval, listed);
      const { first, second } = await numbersOf(own, listed);
      const typing: Typing = {
        typed(number, when, kept) {
          if (!triesOpen(kept, when)) refuse("tries");
          step(1, when);
          compareTyped(second, number, when, kept);
          return sponsor;
        },
      };
      return { own, first, ...typing };
    },
  };
}

const QR_PREFIX = "RD1.";

/** The text of a code a new device shows: its side, ID, secret, offer. */
export function codeText(id: string, secret: Bytes, shown: string): string {
  const side = new Uint8Array([1]);
  const body = concat(side, fromBase64(id), secret, fromBase64(shown));
  return QR_PREFIX + toBase64(body);
}

/**
 * The proof that whoever scanned the code made its offer: an HMAC by the
 * code's secret over the hashes of both offers.
 */
export async function proofOf(
  secret: Bytes,
  shown: string,
  scanning: Signed,
): Promise<string> {
  const key = await crypto.subtle.importKey(
    "raw",
    secret,
    { name: "HMAC", hash: "SHA-256" },
    false,
    ["sign"],
  );
  const data = input(
    "approval-qr",
    fromBase64(shown),
    fromBase64(await offerHash(scanning)),
  );
  return toBase64(new Uint8Array(await crypto.subtle.sign("HMAC", key, data)));
}

/**
 * Begins the approval `id` by a code. `own` is given to garam; `code` is
 * drawn on the screen, and its secret never goes to garam.
 */
export async function showCode(as: AsNew, id: string, now: number) {
  const approval: Approval = { id, way: "qr" };
  const own = await signOffer(as, approval, now);
  const shown = await offerHash(own);
  const secret = crypto.getRandomValues(new Uint8Array(32));
  const step = steps(now);
  return {
    own,
    code: codeText(id, secret, shown),
    /** Takes the offer of the device that scanned, and its proof. */
    async offer(listed: Signed, proof: string, at: number): Promise<Sponsor> {
      step(0, at);
      if ((await proofOf(secret, shown, listed)) !== proof) refuse("proof");
      return readListedOffer(as, approval, listed);
    },
  };
}

/**
 * Refuses a list other than the one of the approval: it goes on from the
 * place the listed device's offer names and adds this device, as its own
 * offer has it, by that device's signature.
 */
export async function joined(
  list: DeviceList,
  sponsor: Sponsor,
): Promise<void> {
  const at = list.sequenceOf(sponsor.list.hash);
  if (at === 0 || list.id !== sponsor.list.id || at !== sponsor.list.sequence) {
    refuse("approval_list");
  }
  const added = encode(sponsor.own);
  const by = await deviceId(sponsor.device.identityKey);
  for (const entry of list.entries.slice(at)) {
    const e = decode(fromBase64(entry.document), addition);
    // A removal holds an ID here, which is never the device.
    if (!same(encode(e.device), added)) continue;
    if (e.signer !== by) refuse("approval_list");
    // One that was removed since has no key here.
    const key = list.device(by)?.approvalKey;
    if (!key || !same(encode(key), encode(sponsor.device.approvalKey))) {
      refuse("approval_list");
    }
    return;
  }
  refuse("approval_list");
}

// What `joined` reads of an entry that the list took already.
const addition = obj({
  account: str,
  at: int,
  device: any,
  op: str,
  previous: opt(hash),
  sequence: int,
  signer: hash,
  v: int,
});

/**
 * What a passkey is asked to sign to approve a send: the hash of what
 * the host said it would send, and nothing a viewer made.
 */
export function sendChallenge(approval: {
  account: string;
  button: "allow_once" | "reject_once";
  card: string;
  device: string;
  digest: string;
  host: string;
  value: string;
}): Promise<string> {
  return hashOf("send-approval", encode({ ...approval, v: VERSION }));
}
