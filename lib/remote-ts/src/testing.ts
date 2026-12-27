import { readFileSync } from "node:fs";

import { Refusal } from "./refusal";

/** A file of the specification's test vectors. */
export function vectors<T>(name: string): T {
  const path = new URL(
    `../../../specs/remote-devices/vectors/${name}`,
    import.meta.url,
  );
  return JSON.parse(readFileSync(path, "utf8")) as T;
}

/** The reason something was refused with, "" where it was taken. */
export async function reasonOf(run: () => unknown): Promise<string> {
  try {
    await run();
    return "";
  } catch (error) {
    if (error instanceof Refusal) return error.reason;
    throw error;
  }
}
