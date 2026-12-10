import type { Participant } from "./hub";

export type Names = (id: string) => string;

// The name each participant goes by, and the id of one not read yet.
export const nameOf =
  (all: Participant[] = []): Names =>
  (id) =>
    all.find((one) => one.id === id)?.name ?? id;
