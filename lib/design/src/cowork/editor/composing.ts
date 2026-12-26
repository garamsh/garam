import { flushSync } from "react-dom";

// A person composing a character (Hangul, kana, pinyin) holds an
// unfinished one in the line. Anything that redraws the screen while
// they do makes the character flicker, or ends it early, so what a
// keystroke would set off waits here until the character is finished:
// the page's store, the save state, a bot's cursor, the commands and
// marks that follow the caret. It all runs the moment composing ends,
// in one redraw, before the next character can begin.
let on = false;
let waiting = new Map<unknown, () => void>();

const end = () => {
  if (!on) return;
  on = false;
  const run = [...waiting.values()];
  waiting = new Map();
  if (!run.length) return;
  flushSync(() => {
    for (const fn of run) fn();
  });
};

if (typeof document !== "undefined") {
  document.addEventListener("compositionstart", () => (on = true), true);
  // On the window, after every handler below it has seen the end.
  addEventListener("compositionend", end);
  // A composition dropped without its end (the window loses the focus).
  addEventListener("blur", end);
}

export const composing = {
  get on() {
    return on;
  },
  // Ends the character being composed, as a press on a menu beside the
  // line does: the line has it whole, and an input method that goes on
  // composing in a line rewritten under it would write it once more.
  // True where there was one. The caret may be lost by it.
  finish(): boolean {
    if (!on) return false;
    const held = document.activeElement;
    if (held instanceof HTMLElement) {
      held.blur();
      held.focus();
    }
    end();
    return true;
  },
  // Runs now, or once composing ends. A later call with the same key
  // takes the earlier one's place, so one line reports itself once.
  after(key: unknown, fn: () => void) {
    if (on) waiting.set(key, fn);
    else fn();
  },
};
