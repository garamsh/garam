/** The reasons the specification refuses with. */
export type Reason =
  | "form"
  | "size"
  | "version"
  | "signature"
  | "account"
  | "device"
  | "first"
  | "previous"
  | "signer"
  | "signer_kind"
  | "device_known"
  | "device_unknown"
  | "too_many"
  | "fork"
  | "older"
  | "sequence_low"
  | "sequence_same";

/** What this library refuses something with. */
export class Refusal extends Error {
  constructor(readonly reason: Reason) {
    super(`remote.${reason}`);
    this.name = "Refusal";
  }
}

/** Throws the refusal of that reason. */
export function refuse(reason: Reason): never {
  throw new Refusal(reason);
}
