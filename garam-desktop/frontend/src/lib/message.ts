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

type Say = (word: Word, values?: Record<string, string>) => string;

const textOf = (error: unknown) =>
  error instanceof Error ? error.message : String(error);

// Why a call to the core failed, in the language t speaks: undefined
// where the page has no words for it. A panic is a defect, which the
// core logs and the person cannot act on in its own words, so the page
// words it itself, and so with a server not reached.
export const worded = (error: unknown, t: Say) => {
  const coded = codeOf(error);
  const word = coded && `error.${coded.code}`;
  if (coded && word && word in en) return t(word as Word, coded.params);
  const text = textOf(error);
  return panicked.test(text) ? t("error.internal") : unreached(text, t);
};

// What a failed call to the core says: why in the page's words, or the
// core's own text. t defaults to English where a screen passes none.
export const message = (
  error: unknown,
  t: Say = (word, values) => translate("en", word, values),
) => worded(error, t) ?? textOf(error);
