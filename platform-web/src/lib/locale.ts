/** The languages the console words itself in. */
export const LOCALES = ["en", "ko"] as const;
export type Locale = (typeof LOCALES)[number];

/**
 * The language a request asks for: the first `Accept-Language` entry
 * naming Korean or English, English where none does. Korean and English
 * are equally first-class (web-app.md §Visual system), so neither is
 * the other's fallback beyond a request that names neither.
 */
export function resolveLocale(acceptLanguage: string | null): Locale {
  for (const entry of (acceptLanguage ?? "").split(",")) {
    const tag = entry.split(";")[0]?.trim().toLowerCase() ?? "";
    if (tag === "ko" || tag.startsWith("ko-")) return "ko";
    if (tag === "en" || tag.startsWith("en-")) return "en";
  }
  return "en";
}
