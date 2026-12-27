// What the Devices screen asks of the app that mounts it (ADR-0447).

export type RemoteKind = "pc" | "phone" | "browser";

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
}

export interface RemoteStatus {
  on: boolean;
  // Why it stands still until the person goes on, "" where it does not.
  stopped: string;
  // Whether this PC is in a list of devices.
  listed: boolean;
  // Whether this PC serves the browsers of the list.
  web: boolean;
  // What the other devices call this PC.
  name: string;
  devices: RemoteDevice[];
  // The code of why it is not connected, "" where it is or is off.
  problem: string;
  clockWrong: boolean;
}

export interface RemoteApproval {
  side: "listed" | "new";
  way: "qr" | "numbers";
  step: "other" | "number" | "confirm" | "list" | "done" | "ended";
  // The rows of the QR code to show, a "1" for a dark module.
  qr: string[];
  // The number to show, "" for none.
  number: string;
  other?: { name: string; kind: RemoteKind };
  // Why it ended: "number", "tries", "late" or "other".
  reason: string;
  // When it is over, in milliseconds.
  ends: number;
}

export interface RemotePort {
  status(): Promise<RemoteStatus>;
  // Whether the account has a list this PC is not in.
  elsewhere(): Promise<boolean>;
  // Whether a device began an approval that join would take up.
  approvable(): Promise<boolean>;
  turnOn(): Promise<void>;
  startAnew(): Promise<void>;
  turnOff(): Promise<void>;
  serveWeb(on: boolean): Promise<void>;
  goOn(): Promise<void>;
  add(kind: RemoteKind): Promise<RemoteApproval>;
  join(): Promise<RemoteApproval>;
  approval(): Promise<RemoteApproval | undefined>;
  typeNumber(number: string): Promise<RemoteApproval>;
  confirm(): Promise<RemoteApproval>;
  cancel(): Promise<void>;
  remove(id: string): Promise<void>;
  seen(): Promise<void>;
}
