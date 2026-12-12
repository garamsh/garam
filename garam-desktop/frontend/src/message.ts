import type { Word } from "./messages.en";
import { translate } from "./i18n";

// What the core's binding says where a bound method panicked: the Go
// method's name and the runtime's own words.
const panicked = /\.[A-Za-z]+Service\.\w+: panic: /;

// What a failed call to the core says. A panic is a defect, which the
// core logs and the person cannot act on in its own words, so the page
// words it itself: in the language t speaks, or in English where a
// screen passes none. What else the core returned is its own text.
export const message = (
  error: unknown,
  t: (word: Word) => string = (word) => translate("en", word),
) => {
  const text = error instanceof Error ? error.message : String(error);
  return panicked.test(text) ? t("error.internal") : text;
};
