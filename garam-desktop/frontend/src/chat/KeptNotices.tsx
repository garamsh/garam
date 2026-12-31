import { KeptDialog } from "@garam/design/chat/manage";
import { createContext, type ReactNode, useContext, useState } from "react";

import { useT } from "../i18n";

// What a deleted chat left on this PC.
export interface Kept {
  // The engine that keeps a record the daemon cannot remove.
  keptBy?: string;
  // The program this PC lacks to remove that record.
  missing?: string;
  // This PC goes on trying to remove that record.
  retries?: boolean;
  // A bot of the chat is gone, so what its engine recorded may be there.
  botRemoved?: boolean;
}

// The line that says what stayed, none where nothing did.
export function useKeptNote() {
  const t = useT();
  return ({ keptBy, missing, retries, botRemoved }: Kept) =>
    [
      keptBy &&
        (missing
          ? t("chat.deleteKeptMissing", { engine: keptBy, program: missing })
          : t(retries ? "chat.deleteKeptRetried" : "chat.deleteKept", {
              engine: keptBy,
            })),
      botRemoved && t("chat.deleteKeptRemoved"),
    ]
      .filter(Boolean)
      .join(" ") || undefined;
}

const Tell = createContext<(title: string, left: Kept) => void>(() => {});

// Says what stayed of a chat deleted along with something else.
export const useTellKept = () => useContext(Tell);

// Shows that line above the whole app, so that it outlives the screen the
// deletion came from, such as the profile of a bot deleted with its chat.
export function KeptNotices({ children }: { children: ReactNode }) {
  const t = useT();
  const keptNote = useKeptNote();
  const [notice, setNotice] = useState<{ title: string; note: string }>();
  return (
    <Tell.Provider
      value={(title, left) => {
        const note = keptNote(left);
        // A deletion that left nothing takes no earlier line away.
        if (note) setNotice({ title, note });
      }}
    >
      {children}
      {notice && (
        <KeptDialog
          title={notice.title}
          note={notice.note}
          done={t("chat.ok")}
          close={() => setNotice(undefined)}
        />
      )}
    </Tell.Provider>
  );
}
