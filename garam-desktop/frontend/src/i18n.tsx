import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from "react";

import { en, type Word } from "./messages.en";
import { ko } from "./messages.ko";
import { OS_WORDS } from "./lib/osWords";

// What the person chose: a language of the app's words, or the one the
// computer uses.
export type Language = "system" | "en" | "ko";

// A language the app's words are written in.
export type Spoken = Exclude<Language, "system">;

const BASE: Record<Spoken, Record<Word, string>> = { en, ko };
let WORDS = BASE;

// The particle after "이 PC" as it reads after "이 Mac", which ends in a
// consonant where "PC" ends in a vowel.
const PARTICLES: Record<string, string> = {
  가: "이",
  는: "은",
  를: "을",
  와: "과",
  로: "으로",
  라: "이라",
  나: "이나",
  였: "이었",
  여서: "이어서",
  야: "이야",
  랑: "이랑",
};

const PARTICLE = new RegExp(
  `이 PC(${Object.keys(PARTICLES)
    .sort((a, b) => b.length - a.length)
    .join("|")})?`,
  "g",
);

// macWords calls the computer a Mac where a sentence calls it a PC.
// "another PC" is some other computer and stays.
export function macWords(text: string): string {
  return text
    .replace(/\b([Tt]his|[Yy]our) PC\b/g, "$1 Mac")
    .replace(
      PARTICLE,
      (_whole, particle?: string) =>
        `이 Mac${particle ? PARTICLES[particle] : ""}`,
    );
}

// nameComputer words the table for the computer the app runs on, once
// ahead of the first screen.
export function nameComputer(os: string) {
  const own = os === "darwin" || os === "windows" ? OS_WORDS[os] : undefined;
  const table = (language: Spoken) => {
    const words = { ...BASE[language], ...own?.[language] };
    if (os === "darwin")
      for (const key of Object.keys(words) as Word[])
        words[key] = macWords(words[key]);
    return words;
  };
  WORDS = own ? { en: table("en"), ko: table("ko") } : BASE;
}

// This PC's copy of the account's choice.
const STORAGE_KEY = "garam-desktop:language";

// What a person chose with no account signed in, which is this PC's own.
const HERE_KEY = "garam-desktop:language-here";

// parseLanguage reads what was stored or the core answered; anything
// else is the system's.
export function parseLanguage(value: unknown): Language {
  return value === "en" || value === "ko" ? value : "system";
}

function languageAt(key: string) {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

// storedLanguage is the choice last kept on this PC, the account's
// before this PC's own, which the first screen uses before the account
// has answered.
export function storedLanguage(): Language {
  return parseLanguage(languageAt(STORAGE_KEY) ?? languageAt(HERE_KEY));
}

function keepLanguage(language: Language, key = STORAGE_KEY) {
  try {
    window.localStorage.setItem(key, language);
  } catch {
    // The choice still applies until the app closes.
  }
}

// spoken is the language the words are in: the chosen one, or Korean
// where the computer's language is Korean and English otherwise.
export function spoken(language: Language, system: string): Spoken {
  if (language !== "system") return language;
  return system.toLowerCase().startsWith("ko") ? "ko" : "en";
}

// translate is the word in the language, with each {name} in it filled
// from values.
export function translate(
  language: Spoken,
  word: Word,
  values?: Record<string, string | number>,
): string {
  const text = WORDS[language][word];
  return values
    ? text.replace(/\{(\w+)\}/g, (whole, name: string) =>
        name in values ? String(values[name]) : whole,
      )
    : text;
}

// What the page asks of the core about the language.
export type LanguageCore = {
  language: () => Promise<string>;
  setLanguage: (language: Language) => Promise<string>;
};

type Value = {
  // What the person chose.
  language: Language;
  // The language the words are in.
  spoken: Spoken;
  // Keeps the choice with the account, or on this PC alone where no
  // account is signed in, and puts it on the page.
  choose: (language: Language, withAccount?: boolean) => Promise<void>;
  // Reads the choice from the account again, as after signing in.
  refresh: () => void;
  // Forgets the account's choice and this PC's copy of it, as after
  // signing out, so the next account does not start in this one's
  // language. What was chosen with no account signed in applies again.
  forget: () => void;
};

const Context = createContext<Value>({
  language: "system",
  spoken: "en",
  choose: async () => {},
  refresh: () => {},
  forget: () => {},
});

// LanguageProvider holds the language of the app's words. It starts from
// what this PC last kept and takes what the account says once it can
// be read, so the choice follows the person to any computer. The copy
// is the account's, so it is forgotten when the account signs out.
export function LanguageProvider({
  core,
  children,
}: {
  core: LanguageCore;
  children: ReactNode;
}) {
  const [language, setLanguage] = useState(storedLanguage);
  const [system] = useState(() => window.navigator.language);
  const refresh = useCallback(() => {
    core.language().then(
      (kept) => {
        const chosen = parseLanguage(kept);
        keepLanguage(chosen);
        setLanguage(chosen);
      },
      () => {
        // Not signed in or not reachable: this PC's last choice stands.
      },
    );
  }, [core]);
  useEffect(refresh, [refresh]);
  const forget = useCallback(() => {
    try {
      window.localStorage.removeItem(STORAGE_KEY);
    } catch {
      // A copy that stays is read over by the next account's choice.
    }
    setLanguage(parseLanguage(languageAt(HERE_KEY)));
  }, []);
  const choose = useCallback(
    async (chosen: Language, withAccount = true) => {
      const kept = withAccount
        ? parseLanguage(await core.setLanguage(chosen))
        : chosen;
      keepLanguage(kept, withAccount ? STORAGE_KEY : HERE_KEY);
      setLanguage(kept);
    },
    [core],
  );
  const words = spoken(language, system);
  useEffect(() => {
    document.documentElement.lang = words;
  }, [words]);
  const value = useMemo(
    () => ({ language, spoken: words, choose, refresh, forget }),
    [language, words, choose, refresh, forget],
  );
  return <Context.Provider value={value}>{children}</Context.Provider>;
}

// useLanguage is the person's choice and how to change it.
export const useLanguage = () => useContext(Context);

// useT is the app's word in the person's language: t("menu.chat").
export function useT() {
  const { spoken: words } = useContext(Context);
  return useCallback(
    (word: Word, values?: Record<string, string | number>) =>
      translate(words, word, values),
    [words],
  );
}

// The locale dates and times are written in: the language of the words,
// in the computer's region.
export function localeOf(words: Spoken, system: string): string {
  try {
    const { region } = new Intl.Locale(system);
    return region ? `${words}-${region}` : words;
  } catch {
    // A computer set to C.UTF-8 gives a name that is no language.
    return words;
  }
}

export function useLocale() {
  const { spoken: words } = useContext(Context);
  return localeOf(words, window.navigator.language);
}

// Every clock of the app has 24 hours, with two digits of the hour, so
// midnight is 00:05 in every language.
function twentyFour(
  options?: Intl.DateTimeFormatOptions,
): Intl.DateTimeFormatOptions {
  return {
    ...options,
    ...(options?.hour && { hour: "2-digit" }),
    hourCycle: "h23",
  };
}

// useFormat writes dates and times the way the person's language does,
// and its region does: the region is the computer's, so American
// English reads Dec 28 and British English 28 Dec. A time of day is
// written on a 24-hour clock in all of them.
export function useFormat() {
  const locale = useLocale();
  return useMemo(
    () => ({
      date: (
        at: string | number | Date,
        options?: Intl.DateTimeFormatOptions,
      ) => new Date(at).toLocaleDateString(locale, options),
      dateTime: (
        at: string | number | Date,
        options?: Intl.DateTimeFormatOptions,
      ) => new Date(at).toLocaleString(locale, twentyFour(options)),
      time: (
        at: string | number | Date,
        options?: Intl.DateTimeFormatOptions,
      ) => new Date(at).toLocaleTimeString(locale, twentyFour(options)),
    }),
    [locale],
  );
}
