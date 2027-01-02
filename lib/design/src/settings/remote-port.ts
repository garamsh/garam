// What the Devices screen asks of the app that mounts it (ADR-0447).

export type RemoteKind = "pc" | "phone";

export interface RemoteDevice {
  id: string;
  name: string;
  kind: RemoteKind;
  // This PC.
  self: boolean;
  // When it was added, in milliseconds, and the name of the device that
  // approved it, "" for the one that began the list.
  added: number;
  by: string;
  // One the person has not yet said they saw.
  fresh: boolean;
}

export interface RemoteStatus {
  on: boolean;
  // Why it stands still until the person goes on, "" where it does not.
  stopped: string;
  // Whether this PC is in a list of devices.
  listed: boolean;
  // What the other devices call this PC.
  name: string;
  devices: RemoteDevice[];
  // The code of why it is not connected, "" where it is or is off.
  problem: string;
  clockWrong: boolean;
}

export interface RemoteApproval {
  // What typeNumber and confirm take, so that an answer goes to the
  // approval the person was shown.
  id: string;
  side: "listed" | "new";
  way: "qr" | "numbers";
  step: "other" | "number" | "confirm" | "list" | "done" | "ended";
  // The rows of the QR code to show, a "1" for a dark module.
  qr: string[];
  // The number to show, "" for none.
  number: string;
  other?: { name: string; kind: RemoteKind; role: "host" | "viewer" | "both" };
  // Why it ended: "number", "tries", "late" or "other".
  reason: string;
  // When it is over, in milliseconds.
  ends: number;
}

// A phone's request that this PC show its approval code (ADR-0514).
export interface RemoteRequest {
  id: string;
  // What the phone calls itself, made fit to show.
  name: string;
  // Remote use is on, so that the code shows with nothing more to ask.
  on: boolean;
}

export interface RemoteRequestPort {
  request(): Promise<RemoteRequest | undefined>;
  // Calls changed where a request may have come, until the answer is
  // called.
  onRequest(changed: () => void): () => void;
  // Shows the code for the phone, turning remote use on first where it is
  // off.
  accept(id: string): Promise<RemoteApproval>;
  close(id: string, never: boolean): Promise<void>;
  takes(): Promise<boolean>;
  take(take: boolean): Promise<void>;
}

export interface RemotePort {
  // Absent where no phone can ask this app.
  requests?: RemoteRequestPort;
  status(): Promise<RemoteStatus>;
  // Whether the account has a list this PC is not in.
  elsewhere(): Promise<boolean>;
  // Whether a device began an approval that join would take up.
  approvable(): Promise<boolean>;
  turnOn(): Promise<void>;
  startAnew(): Promise<void>;
  turnOff(): Promise<void>;
  goOn(): Promise<void>;
  add(kind: RemoteKind): Promise<RemoteApproval>;
  join(): Promise<RemoteApproval>;
  approval(): Promise<RemoteApproval | undefined>;
  typeNumber(id: string, number: string): Promise<RemoteApproval>;
  confirm(id: string): Promise<RemoteApproval>;
  // Takes back the step the person is being asked about, or ends the
  // approval. It fails where what they confirmed is being signed.
  cancel(): Promise<void>;
  remove(id: string): Promise<void>;
  seen(id: string): Promise<void>;
}
