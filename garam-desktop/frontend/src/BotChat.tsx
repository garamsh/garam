import { Button } from "@garam/design/ui/button";
import { Textarea } from "@garam/design/ui/textarea";
import { ArrowUpIcon } from "lucide-react";
import {
  type Dispatch,
  type Ref,
  type SetStateAction,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";

import type { HubCore } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { useT } from "./i18n";
import { message } from "./message";
import { Transcript } from "./Transcript";
import { usePolled } from "./usePolled";

// The one chat of the owner with a bot: its messages in order and a
// box to write in. draft is kept by the screen, so that an item of
// Work can be quoted into it.
export function BotChat({
  core,
  bot,
  draft,
  setDraft,
  boxRef,
}: {
  core: HubCore;
  bot: string;
  draft: string;
  setDraft: Dispatch<SetStateAction<string>>;
  // The box to write in, so the screen can move focus to it.
  boxRef?: Ref<HTMLTextAreaElement>;
}) {
  const t = useT();
  const read = useCallback(() => core.conversation(bot), [core, bot]);
  const { data: entries, failure, refresh } = usePolled(read);
  const [sending, setSending] = useState(false);
  const [sendFailure, setSendFailure] = useState<string>();
  const end = useRef<HTMLDivElement>(null);
  const count = entries?.length;
  useEffect(() => {
    end.current?.scrollIntoView?.({ block: "end" });
  }, [count]);
  const send = () => {
    if (sending || !draft.trim()) return;
    setSending(true);
    setSendFailure(undefined);
    core.send(bot, draft).then(
      () => {
        // What was typed meanwhile stays.
        setDraft((now) => (now === draft ? "" : now));
        setSending(false);
        refresh();
      },
      (error: unknown) => {
        setSendFailure(t("botChat.sendFailed", { reason: message(error, t) }));
        setSending(false);
      },
    );
  };
  return (
    <section
      aria-label={t("botChat.title", { name: bot })}
      className="flex min-h-0 flex-1 flex-col"
    >
      <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto px-6 pt-6 pb-4">
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {t("botChat.readFailed", { reason: failure })}
          </p>
        )}
        {entries?.length === 0 && !failure && (
          <div className="flex flex-1 flex-col items-center justify-center gap-3 text-sm text-muted-foreground">
            <HubAvatar id={bot} size={64} />
            {t("conversation.empty")}
          </div>
        )}
        {entries && entries.length > 0 && (
          <Transcript
            entries={entries}
            left={bot}
            names={(id) => (id === bot ? bot : t("conversation.you"))}
          />
        )}
        <div ref={end} />
      </div>
      <div className="flex flex-col gap-2 px-6 pb-6">
        {sendFailure && (
          <p role="alert" className="text-xs text-danger">
            {sendFailure}
          </p>
        )}
        <form
          onSubmit={(event) => {
            event.preventDefault();
            send();
          }}
          className="flex items-end gap-2 rounded-2xl border bg-card p-2.5"
        >
          <Textarea
            ref={boxRef}
            aria-label={t("botChat.message", { name: bot })}
            placeholder={t("botChat.message", { name: bot })}
            value={draft}
            rows={1}
            onChange={(event) => setDraft(event.target.value)}
            // Enter sends and Shift+Enter breaks the line. An Enter that
            // ends an input method's composition, as in Korean, is
            // neither.
            onKeyDown={(event) => {
              if (
                event.key !== "Enter" ||
                event.shiftKey ||
                event.nativeEvent.isComposing
              )
                return;
              event.preventDefault();
              send();
            }}
            className="max-h-40 min-h-8 border-0 bg-transparent shadow-none focus-visible:ring-0"
          />
          <Button
            type="submit"
            size="icon"
            aria-label={t("botChat.send")}
            disabled={sending || !draft.trim()}
          >
            <ArrowUpIcon aria-hidden />
          </Button>
        </form>
      </div>
    </section>
  );
}
