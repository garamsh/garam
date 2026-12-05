// What a failed call to the core says.
export const message = (error: unknown) =>
  error instanceof Error ? error.message : String(error);
