import type { Core } from "../core/place";
import { usePolled } from "./usePolled";

export type Names = (id: string) => string;

// The name each participant or group goes by, and the id of one not
// read yet.
export const nameOf =
  (all: { id: string; name: string }[] = []): Names =>
  (id) =>
    all.find((one) => one.id === id)?.name ?? id;

// The name a bot of this PC is read by: the one the person typed, which
// the participants hold under the ID the place knows the bot by.
export function useNames(core: Pick<Core, "participants">): Names {
  return nameOf(usePolled(core.participants).data);
}
