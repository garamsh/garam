// What the seats' screens are given of a seat. Each app reads these its
// own way, and who may do what is the platform's answer alone.

export interface SeatTerms {
  name: string;
  // What the seat is for, in a few words; empty where nobody wrote it.
  job: string;
  // Absent where the caller may not read them.
  instructions?: string;
}

export type SeatRightKind =
  "team" | "project" | "role" | "page" | "app_connection" | "policy";

export interface SeatRight {
  id: string;
  kind: SeatRightKind;
  // What the resource is called; absent where the caller may not read
  // it.
  name?: string;
  role?: string;
  // Whether the caller may give it now.
  givable: boolean;
}

export interface Choice {
  id: string;
  name: string;
}
