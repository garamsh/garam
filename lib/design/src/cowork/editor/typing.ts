import { useSyncExternalStore } from "react";

import { composing } from "./composing";

// What a bot is doing on a page right now, which is not part of the
// page: how many characters of a line it has written so far, which
// line holds its cursor, and the lines it wrote lately, which keep a
// faint line at their edge until a person edits them or a few seconds
// pass. Only the finished text goes into the page's blocks.
export type Typing = {
  // Characters of a line shown so far; absent when it is whole.
  shown: Record<string, number>;
  // A table being written: the row and cell the cursor is in, and the
  // characters of that cell shown so far. Rows above are whole, cells
  // after it empty; absent when the table is whole.
  cells: Record<string, { row: number; col: number; chars: number }>;
  // The line holding the one cursor, and the line it has just left.
  cursor: string | null;
  leaving: string | null;
  // Lines written lately: "on" is faint, "fade" is going.
  trail: Record<string, "on" | "fade">;
  // Where a bot is in its task, by the id of its own line.
  progress: Record<string, { at: number; of: number }>;
};

let state: Typing = {
  shown: {},
  cells: {},
  cursor: null,
  leaving: null,
  trail: {},
  progress: {},
};
const listeners = new Set<() => void>();
// The bot goes on writing while a person composes a character, and the
// screen catches up with it when the character is finished.
const tell = () => {
  for (const l of listeners) l();
};
const emit = (next: Partial<Typing>) => {
  state = { ...state, ...next };
  composing.after(tell, tell);
};

export const typing = {
  get: () => state,
  show(id: string, chars: number | null) {
    const shown = { ...state.shown };
    if (chars === null) delete shown[id];
    else shown[id] = chars;
    emit({ shown });
  },
  cell(id: string, at: { row: number; col: number; chars: number } | null) {
    const cells = { ...state.cells };
    if (at === null) delete cells[id];
    else cells[id] = at;
    emit({ cells });
  },
  moveCursor(id: string) {
    emit({ cursor: id, leaving: null });
  },
  // The name tag goes in 150ms; the line it leaves behind stays.
  leave() {
    const gone = state.cursor;
    if (!gone) return;
    emit({ cursor: null, leaving: gone });
    setTimeout(() => {
      if (state.leaving === gone) emit({ leaving: null });
    }, 150);
  },
  progress(key: string, at: number, of: number) {
    emit({ progress: { ...state.progress, [key]: { at, of } } });
  },
  endProgress(key: string) {
    const progress = { ...state.progress };
    delete progress[key];
    emit({ progress });
  },
  // Lines the bot has written keep a faint edge for six seconds, and
  // it goes over 600ms; a person editing a line ends it at once.
  trail(ids: string[]) {
    const trail = { ...state.trail };
    for (const id of ids) trail[id] = "on";
    emit({ trail });
    setTimeout(() => {
      const fading = { ...state.trail };
      for (const id of ids) if (fading[id] === "on") fading[id] = "fade";
      emit({ trail: fading });
      setTimeout(() => {
        const rest = { ...state.trail };
        for (const id of ids) if (rest[id] === "fade") delete rest[id];
        emit({ trail: rest });
      }, 600);
    }, 6000);
  },
  release(id: string) {
    if (!state.trail[id]) return;
    const trail = { ...state.trail };
    delete trail[id];
    emit({ trail });
  },
};

export function useTyping(): Typing {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    () => state,
  );
}
