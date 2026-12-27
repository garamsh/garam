// A browser being approved (spec 6): the new device's part alone. A
// browser approves no device, and it shows a code or two numbers but
// scans none.
//
// An approval is a row of steps. Each step is given by the one before,
// is taken once and within two minutes, and with any refusal the
// approval is over. The listed device's offer comes out only at the
// end, as a sponsor.
import {
  checkId,
  checkProof,
  codeText,
  commitmentOf,
  compareTyped,
  numbersOf,
  offerHash,
  readListedOffer,
  signOffer,
  steps,
  triesOpen,
  type Approval,
  type AsNew,
  type Sponsor,
  type Tries,
} from "./approval-steps";
import { fromBase64, same } from "./bytes";
import { deviceId } from "./device";
import type { DeviceList } from "./device-list";
import { decode, encode, hashOf, VERSION, type Signed } from "./document";
import { refuse } from "./refusal";
import { any, hash, int, obj, opt, str } from "./shape";

export type { AsNew, Sponsor, Tries, Way } from "./approval-steps";

/** A browser that waits for the person to type the second number. */
export type Typing = {
  /**
   * Takes the number the person typed. `tries` is stored before the
   * answer is shown.
   */
  typed(number: string, now: number, tries: Tries): Sponsor;
};

/**
 * Begins the approval `id` by two numbers. The commitment alone is
 * given to garam.
 */
export async function beginNumbers(
  as: AsNew,
  id: string,
  now: number,
  tries: Tries,
) {
  checkId(id);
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

/**
 * Begins the approval `id` by a code. `own` is given to garam; `code`
 * is drawn on the screen, and its secret never goes to garam.
 */
export async function showCode(as: AsNew, id: string, now: number) {
  checkId(id);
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
      await checkProof(secret, shown, listed, proof);
      return readListedOffer(as, approval, listed);
    },
  };
}
/**
 * Refuses a list other than the one of the approval: it goes on from
 * the place the listed device's offer names and adds this device, as
 * its own offer has it, by that device's signature. It answers the hash
 * of the entry that added it, which `signLeaving` names.
 */
export async function joined(
  list: DeviceList,
  sponsor: Sponsor,
): Promise<string> {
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
    return hashOf("list-entry", fromBase64(entry.document));
  }
  return refuse("approval_list");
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
