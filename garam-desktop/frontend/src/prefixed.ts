// The words of a shared part under a prefix of the app's own, so that
// they join one table without clashing with the app's.
export function prefixed<P extends string, K extends string>(
  prefix: P,
  words: Record<K, string>,
): Record<`${P}${K}`, string> {
  return Object.fromEntries(
    Object.entries<string>(words).map(([key, word]) => [prefix + key, word]),
  ) as Record<`${P}${K}`, string>;
}
