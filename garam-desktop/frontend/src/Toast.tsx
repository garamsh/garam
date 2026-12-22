import { useEffect } from "react";

import { useT } from "./i18n";

// A pause just asked for, which Start takes back.
export interface Undoable {
  name: string;
  says: string;
}

const STAYS_MS = 10_000;

export function Toast({
  done,
  undo,
  dismiss,
}: {
  done: Undoable;
  undo?: (name: string) => void;
  dismiss: () => void;
}) {
  const t = useT();
  useEffect(() => {
    const gone = setTimeout(dismiss, STAYS_MS);
    return () => clearTimeout(gone);
  }, [done, dismiss]);
  return (
    <div
      role="status"
      className="fixed bottom-4 left-1/2 flex -translate-x-1/2 items-center gap-4 rounded-xl bg-foreground py-2.5 pr-3 pl-4 text-sm whitespace-nowrap text-background shadow-lg"
    >
      {done.says}
      {undo && (
        <button
          type="button"
          onClick={() => undo(done.name)}
          className="font-semibold underline-offset-4 hover:underline"
        >
          {t("toast.undo")}
        </button>
      )}
    </div>
  );
}
