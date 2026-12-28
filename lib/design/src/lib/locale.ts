// The language dates and times are written in, as Intl takes it: the
// app's where it says one, else the computer's. A computer set to
// C.UTF-8 gives a name that is no language, which Intl throws on.
export function intlLocale(chosen?: string): string {
  const name = chosen ?? navigator.language;
  try {
    Intl.getCanonicalLocales(name);
    return name;
  } catch {
    return "en";
  }
}
