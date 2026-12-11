export type Names = (id: string) => string;

// The name each participant or group goes by, and the id of one not
// read yet.
export const nameOf =
  (all: { id: string; name: string }[] = []): Names =>
  (id) =>
    all.find((one) => one.id === id)?.name ?? id;
