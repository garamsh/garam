import { Toast as Stacked } from "@garam/design/ui/toast";
import { FolderInputIcon, PauseIcon, Trash2Icon } from "lucide-react";
import { useState } from "react";

import { useT } from "../i18n";

// A change just made, which can be taken back.
export interface Undoable {
  name: string;
  says: string;
  icon?: keyof typeof ICONS;
}

const ICONS = {
  pause: <PauseIcon aria-hidden />,
  trash: <Trash2Icon aria-hidden />,
  move: <FolderInputIcon aria-hidden />,
};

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
  // Each change stays its own whole time.
  const [last, setLast] = useState({ done, n: 0 });
  if (last.done !== done) setLast({ done, n: last.n + 1 });
  return (
    <Stacked
      key={last.n}
      title={done.says}
      icon={done.icon && ICONS[done.icon]}
      action={undo && { label: t("toast.undo"), run: () => undo(done.name) }}
      duration={STAYS_MS}
      first
      close={dismiss}
    />
  );
}
