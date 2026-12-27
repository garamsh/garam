import { spoken, storedLanguage, translate } from "../i18n";
import type { Word } from "../messages.en";

// How Go says a call did not reach its server: the address it asked,
// the socket it dialled, or what stood in the handshake.
const transport =
  /\b(Get|Post|Put|Patch|Delete|Head) "(https?|wss?):\/\/|\b(dial|read|write) (tcp|udp)\b|\bnet\/http: |\bx509: |\btls: |\bTLS handshake|\bno such host\b|\bfailed to WebSocket dial\b/;
const garam = /:\/\/([^/"\s]*\.)?garam\.sh[:/"]/;

type Say = (word: Word, values?: Record<string, string>) => string;

// The words for a server not reached, in the language chosen now.
const chosen: Say = (word, values) =>
  translate(spoken(storedLanguage(), window.navigator.language), word, values);

export const unreached = (text: string, t: Say) =>
  transport.test(text)
    ? t(garam.test(text) ? "error.unreached.garam" : "error.unreached")
    : undefined;

// Whether what message() answered says a server was not reached.
export const saysUnreached = (reason: string, t: Say) =>
  reason === t("error.unreached.garam") || reason === t("error.unreached");

// Every original already written to the console, so that a read asked
// again and again writes its error once.
const written = new Set<string>();

// Puts words over the Go text of a call that did not reach its server,
// so that no screen shows an address whichever way it shows the error.
export const plain = (error: unknown) => {
  if (!(error instanceof Error)) return;
  const words = unreached(error.message, chosen);
  if (!words) return;
  if (written.size > 100) written.clear();
  if (!written.has(error.message)) console.warn(error.message);
  written.add(error.message);
  error.message = words;
};
