import { NewChatForm } from "@garam/design/chat/new-chat-form";
import {
  Dialog,
  DialogContent,
  DialogDescription,
} from "@garam/design/ui/dialog";
import { useRef } from "react";

import type { Participant } from "../core/hub";
import { HubAvatar } from "../components/HubAvatar";
import { useT } from "../i18n";

// The dialog a chat is started from: the bots found by name or place,
// one of them chosen.
export function NewChat({
  everyone,
  where,
  close,
  choose,
}: {
  // Those a chat can be started with.
  everyone: Participant[];
  // Where each bot runs, by id, once the core has said.
  where: ReadonlyMap<string, string>;
  close: () => void;
  choose: (one: Participant) => void;
}) {
  const t = useT();
  // A chat started takes the focus into its message box, which the
  // dialog would else give back to what opened it.
  const started = useRef(false);
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent
        className="gap-0 rounded-2xl p-0 sm:max-w-120"
        // An Escape that cancels an input method's composition is the
        // input method's.
        onEscapeKeyDown={(event) => {
          if (event.isComposing || event.keyCode === 229)
            event.preventDefault();
        }}
        onCloseAutoFocus={(event) => {
          if (started.current) event.preventDefault();
        }}
      >
        <NewChatForm
          bots={everyone.map((one) => ({
            id: one.id,
            name: one.name,
            detail: one.role || where.get(one.id),
            find: `${one.role} ${where.get(one.id) ?? ""}`,
          }))}
          words={{
            title: t("chat.new"),
            to: t("chat.to"),
            search: t("chat.nameBot"),
            unpick: (name) => t("chat.unpick", { name }),
            noMatch: t("chat.noMatch"),
            list: t("chat.bots"),
            cancel: t("chat.cancel"),
            start: t("chat.start"),
          }}
          mark={(bot) => (
            <span aria-hidden className="shrink-0">
              <HubAvatar id={bot.id} size={26} />
            </span>
          )}
          autoFocus
          start={(id) => {
            const one = everyone.find((other) => other.id === id);
            if (!one) return;
            started.current = true;
            choose(one);
          }}
          cancel={close}
        />
        <DialogDescription className="sr-only">
          {t("chat.newAbout")}
        </DialogDescription>
      </DialogContent>
    </Dialog>
  );
}
