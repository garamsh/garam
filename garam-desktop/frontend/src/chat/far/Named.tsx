import { useT } from "../../i18n";
import type { Word } from "../../messages.en";

// A sentence with a PC's or a bot's name in it, the name set apart so
// that it turns nothing but itself.
export function Named({
  word,
  name,
  values,
}: {
  word: Word;
  name: string;
  values?: Record<string, string | number>;
}) {
  const t = useT();
  const [before, after] = t(word, { ...values, name: "\u0000" }).split(
    "\u0000",
  );
  return (
    <>
      {before}
      <bdi>{name}</bdi>
      {after}
    </>
  );
}
