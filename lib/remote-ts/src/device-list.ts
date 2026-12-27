import { fromBase64 } from "./bytes";
import { checkDevice, device, deviceId, type Device } from "./device";
import { decode, hashOf, sign, verify, VERSION, type Signed } from "./document";
import { Refusal, refuse } from "./refusal";
import { any, hash, int, obj, opt, str, type Of, type Shape } from "./shape";

/** How many devices a list has at once. */
export const MAX_DEVICES = 32;

const entry = obj({
  account: str,
  at: int,
  device: any,
  op: str,
  previous: opt(hash),
  sequence: int,
  signer: hash,
  v: int,
});

type Entry = Of<typeof entry>;

const leaving = obj({ account: str, device: hash, entry: hash, v: int });

function readEntry(given: Signed): Entry {
  return decode(fromBase64(given.document), entry);
}

// The member `device` of an entry has a type by its op. The document
// was compared with its one form as a whole, so only the shape is left.
function inner<T>(value: unknown, shape: Shape<T>): T {
  return shape(value);
}

function validAccount(account: string): boolean {
  return /^[\x21-\x7e]{1,200}$/.test(account);
}

/**
 * Signs the leaving a browser gives garam as it is approved, for the
 * time it is signed out. `entry` is the hash of the entry that added
 * it, as `joined` answers it: after another entry, the newest hash is
 * not that one, and every device would refuse the leaving.
 */
export function signLeaving(
  account: string,
  id: string,
  entry: string,
  identity: CryptoKey,
): Promise<Signed> {
  return sign("leaving", { account, device: id, entry, v: VERSION }, identity);
}

/** Signs the claim that says which session at garam is a device's. */
export function signClaim(
  account: string,
  at: number,
  id: string,
  session: string,
  identity: CryptoKey,
): Promise<Signed> {
  return sign(
    "session",
    { account, at, device: id, session, v: VERSION },
    identity,
  );
}

type State = {
  entries: readonly Signed[];
  hashes: readonly string[];
  /** The listed devices, in the order they were added. */
  listed: ReadonlyMap<string, Device>;
  /** Every device that was ever added. */
  known: ReadonlySet<string>;
  /** The leavings that were taken, which change no rule of the list. */
  left: ReadonlyMap<string, Signed>;
};

/**
 * The signed list of an owner's devices, as far as it was taken. A
 * value never changes: taking something answers a new one, and what is
 * refused leaves the old one as it was.
 *
 * This library approves nobody, so it signs no entry.
 */
export class DeviceList {
  private constructor(
    readonly account: string,
    private readonly state: State,
  ) {}

  /**
   * Takes the entries, the first one first, and then the leavings that
   * were stored beside them. A leaving of a browser that an entry
   * removed since is passed over.
   */
  static async read(
    account: string,
    entries: readonly Signed[],
    leavings: readonly Signed[] = [],
  ): Promise<DeviceList> {
    let l = new DeviceList(account, {
      entries: [],
      hashes: [],
      listed: new Map(),
      known: new Set(),
      left: new Map(),
    });
    for (const one of entries) l = await l.take(one);
    if (l.state.entries.length === 0) refuse("first");
    for (const one of leavings) {
      try {
        l = await l.leave(one);
      } catch (error) {
        if (!l.removed(one)) throw error;
      }
    }
    return l;
  }

  /**
   * Adds a signed entry. `fork` says that the entry would have held in
   * the place of one the list has.
   */
  async take(given: Signed): Promise<DeviceList> {
    try {
      return await this.append(given);
    } catch (error) {
      if (
        error instanceof Refusal &&
        error.reason === "previous" &&
        (await this.forks(given))
      ) {
        refuse("fork");
      }
      throw error;
    }
  }

  private async append(given: Signed): Promise<DeviceList> {
    const e = await this.check(given);
    const listed = new Map(this.state.listed);
    const known = new Set(this.state.known);
    const left = new Map(this.state.left);
    if (e.op === "add") {
      const added = inner(e.device, device);
      const id = await deviceId(added.identityKey);
      listed.set(id, added);
      known.add(id);
    } else {
      const id = inner(e.device, hash);
      listed.delete(id);
      left.delete(id);
    }
    return new DeviceList(this.account, {
      entries: [...this.state.entries, { ...given }],
      hashes: [
        ...this.state.hashes,
        await hashOf("list-entry", fromBase64(given.document)),
      ],
      listed,
      known,
      left,
    });
  }

  private async check(given: Signed): Promise<Entry> {
    const e = readEntry(given);
    if (e.account !== this.account || !validAccount(e.account)) {
      refuse("account");
    }
    const length = this.state.entries.length;
    if (length === 0) {
      await this.checkFirst(given, e);
      return e;
    }
    if (
      e.previous !== this.state.hashes[length - 1] ||
      e.sequence !== length + 1
    ) {
      refuse("previous");
    }
    const signer = this.state.listed.get(e.signer);
    if (!signer) return refuse("signer");
    if (signer.kind === "browser" || !signer.approvalKey) {
      return refuse("signer_kind");
    }
    await verify("list-entry", given, signer.approvalKey.key);
    if (e.op === "add") {
      const added = inner(e.device, device);
      await checkDevice(added, this.account);
      if (this.state.known.has(await deviceId(added.identityKey))) {
        refuse("device_known");
      }
      if (this.state.listed.size >= MAX_DEVICES) refuse("too_many");
    } else if (e.op === "remove") {
      if (!this.state.listed.has(inner(e.device, hash))) {
        refuse("device_unknown");
      }
    } else {
      refuse("form");
    }
    return e;
  }

  private async checkFirst(given: Signed, e: Entry): Promise<void> {
    if (e.sequence !== 1 || e.previous !== undefined || e.op !== "add") {
      refuse("first");
    }
    const first = inner(e.device, device);
    await checkDevice(first, this.account);
    if (e.signer !== (await deviceId(first.identityKey))) refuse("first");
    if (first.kind === "browser" || !first.approvalKey) {
      return refuse("signer_kind");
    }
    await verify("list-entry", given, first.approvalKey.key);
  }

  // Whether an entry that does not go on from the last one would have
  // been taken in another's place.
  private async forks(given: Signed): Promise<boolean> {
    try {
      const e = readEntry(given);
      const its = await hashOf("list-entry", fromBase64(given.document));
      if (this.has(its)) return false;
      const at =
        e.previous === undefined ? -1 : this.state.hashes.indexOf(e.previous);
      let then = new DeviceList(this.account, {
        entries: [],
        hashes: [],
        listed: new Map(),
        known: new Set(),
        left: new Map(),
      });
      for (const one of this.state.entries.slice(0, at + 1)) {
        then = await then.append(one);
      }
      await then.append(given);
      return true;
    } catch (error) {
      if (error instanceof Refusal) return false;
      throw error;
    }
  }

  /** The hash of the first entry, what the list is known by. */
  get id(): string {
    return this.state.hashes[0];
  }

  /** The hash of the last entry and its sequence. */
  get newest(): { hash: string; sequence: number } {
    const sequence = this.state.hashes.length;
    return { hash: this.state.hashes[sequence - 1], sequence };
  }

  has(hash: string): boolean {
    return this.state.hashes.includes(hash);
  }

  /**
   * Refuses with `older` a list that does not hold the last entry a
   * device took before.
   */
  goesOnFrom(last: string): void {
    if (!this.has(last)) refuse("older");
  }

  /**
   * The sequence of the entry with that hash, or 0 where none has it.
   */
  sequenceOf(hash: string): number {
    return this.state.hashes.indexOf(hash) + 1;
  }

  /** The entries as they were signed. */
  get entries(): Signed[] {
    return this.state.entries.map((one) => ({ ...one }));
  }

  /**
   * The listed device of that ID, to show it. A browser that left is
   * listed until an entry removes it: ask `reachable` before anything
   * is sealed to a device or opened from it.
   */
  device(id: string): Device | undefined {
    const found = this.state.listed.get(id);
    return found && structuredClone(found);
  }

  /** The device of that ID where it is listed and did not leave. */
  reachable(id: string): Device | undefined {
    return this.left(id) ? undefined : this.device(id);
  }

  /** The IDs of the listed devices, in the order they were added. */
  get devices(): string[] {
    return [...this.state.listed.keys()];
  }

  /** Takes a browser's leaving. */
  async leave(given: Signed): Promise<DeviceList> {
    const v = decode(fromBase64(given.document), leaving);
    const gone = this.state.listed.get(v.device);
    if (v.account !== this.account) refuse("account");
    if (!gone) return refuse("device_unknown");
    if (gone.kind !== "browser") refuse("device");
    await verify("leaving", given, gone.identityKey);
    if (!(await this.added(v.entry, v.device))) refuse("device");
    const left = new Map(this.state.left).set(v.device, { ...given });
    return new DeviceList(this.account, { ...this.state, left });
  }

  /** Whether the device of that ID is a browser that left. */
  left(id: string): boolean {
    return this.state.left.has(id);
  }

  /** The leavings to store beside the entries. */
  get leavings(): Signed[] {
    return this.devices.flatMap((id) => {
      const one = this.state.left.get(id);
      return one ? [{ ...one }] : [];
    });
  }

  // Whether the entry of that hash is the one that added id.
  private async added(hash: string, id: string): Promise<boolean> {
    const at = this.state.hashes.indexOf(hash);
    if (at < 0) return false;
    const e = readEntry(this.state.entries[at]);
    if (e.op !== "add") return false;
    return (await deviceId(inner(e.device, device).identityKey)) === id;
  }

  private removed(given: Signed): boolean {
    try {
      const v = decode(fromBase64(given.document), leaving);
      return this.state.known.has(v.device) && !this.state.listed.has(v.device);
    } catch {
      return false;
    }
  }
}
