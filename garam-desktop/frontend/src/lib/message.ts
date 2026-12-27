import { unreached } from "../core/unreached";
import { translate } from "../i18n";
import { en, type Word } from "../messages.en";

// What the core's binding says where a bound method panicked: the Go
// method's name and the runtime's own words.
const panicked = /\.[A-Za-z]+Service\.\w+: panic: /;

// The code an error carries from the core (errorx.NewWithCode), which
// the binding puts in the error's cause, and the values its words fill.
export const codeOf = (error: unknown) => {
  const cause = error instanceof Error ? error.cause : undefined;
  if (typeof cause !== "object" || cause === null) return undefined;
  const { code, params } = cause as { code?: unknown; params?: unknown };
  if (typeof code !== "string") return undefined;
  return {
    code,
    params: (typeof params === "object" && params !== null
      ? params
      : {}) as Record<string, string>,
  };
};

// What a failed call to the core says. A coded error is worded in the
// language t speaks, where the page has words for its code; a panic is
// a defect, which the core logs and the person cannot act on in its own
// words, so the page words it itself, and so with a server not reached.
// t defaults to English where a screen passes none. What else the core
// returned is its own text.
export const message = (
  error: unknown,
  t: (word: Word, values?: Record<string, string>) => string = (word, values) =>
    translate("en", word, values),
) => {
  const coded = codeOf(error);
  const word = coded && `error.${coded.code}`;
  if (coded && word && word in en) return t(word as Word, coded.params);
  const text = error instanceof Error ? error.message : String(error);
  if (panicked.test(text)) return t("error.internal");
  return unreached(text, t) ?? text;
};
