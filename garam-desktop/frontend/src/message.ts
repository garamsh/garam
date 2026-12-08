// What the core's binding says where a bound method panicked: the Go
// method's name and the runtime's own words.
const panicked = /\.[A-Za-z]+Service\.\w+: panic: /;

// What a failed call to the core says. A panic is a defect, which the
// core logs and the person cannot act on in its own words.
export const message = (error: unknown) => {
  const text = error instanceof Error ? error.message : String(error);
  return panicked.test(text)
    ? "the app hit an internal error. Restart it and try again."
    : text;
};
