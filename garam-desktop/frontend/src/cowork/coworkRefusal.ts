// What the screens tell a refusal of the core's by.

// The numbers a refused file is worded with.
const SAID = ["limit", "left", "returning", "returnsAt", "retryAfter"] as const;

// Gives an error the HTTP status and the code the screens tell a refusal
// by, which the core puts in its cause, and the numbers it says.
export const refused = (error: unknown): never => {
  if (error instanceof Error) {
    const { status, code, params } = (error.cause ?? {}) as {
      status?: unknown;
      code?: unknown;
      params?: Record<string, string>;
    };
    if (typeof status === "number") Object.assign(error, { status });
    if (typeof code === "string") Object.assign(error, { code });
    for (const name of SAID)
      if (params?.[name] !== undefined)
        Object.assign(error, { [name]: Number(params[name]) });
  }
  throw error;
};
export const call = <T>(work: Promise<T>) => work.catch(refused);

// The page is there no more, or is not the person's to read.
export const gone = (error: unknown) =>
  [403, 404].includes((error as { status?: number }).status ?? 0);
