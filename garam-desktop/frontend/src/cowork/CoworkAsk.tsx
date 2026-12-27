import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@garam/design/ui/dialog";
import { useEffect, useState } from "react";

import type { AskableBot, CoworkNode, CoworkSpace } from "../core/coworkCore";
import { useT } from "../i18n";
import { message } from "../lib/message";

const input =
  "rounded-md border bg-background px-2 py-1 text-sm disabled:opacity-50";

// Ask a bot about a page (ADR-0319): the person picks a bot of this PC
// and writes a question, and the page goes to the bot as a Markdown file
// of their chat with it. An organization's page goes only once its
// server allows the bot to read it; a refusal sends nothing and says
// why.
export function AskDialog({
  cowork,
  node,
  sent,
  close,
}: {
  cowork: CoworkSpace;
  node: CoworkNode;
  sent: (bot: AskableBot) => void;
  close: () => void;
}) {
  const t = useT();
  const [bots, setBots] = useState<AskableBot[]>();
  const [bot, setBot] = useState("");
  const [question, setQuestion] = useState("");
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  useEffect(() => {
    let live = true;
    (cowork.askableBots?.() ?? Promise.resolve([])).then(
      (found) => live && setBots(found),
      (error) => live && setFailure(message(error, t)),
    );
    return () => {
      live = false;
    };
  }, [cowork, t]);
  const chosen = bots?.find((b) => b.id === bot);
  return (
    <Dialog open onOpenChange={(o) => !o && close()}>
      <DialogContent className="max-w-md gap-3">
        <DialogTitle>{t("cowork.askTitle", { name: node.name })}</DialogTitle>
        <DialogDescription>
          {cowork.storage === "pc"
            ? t("cowork.askNote")
            : t("cowork.askOrgNote")}
        </DialogDescription>
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            if (!chosen || !cowork.askBot) return;
            setBusy(true);
            setFailure(undefined);
            cowork
              .askBot(chosen.id, node.id, question)
              .then(
                () => {
                  sent(chosen);
                  close();
                },
                (error) => setFailure(message(error, t)),
              )
              .finally(() => setBusy(false));
          }}
        >
          {bots && bots.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              {t("cowork.askNoBots")}
            </p>
          ) : (
            <select
              aria-label={t("cowork.askBot")}
              value={bot}
              onChange={(e) => setBot(e.target.value)}
              className={input}
            >
              <option value="">{t("cowork.askChoose")}</option>
              {(bots ?? []).map((b) => (
                <option key={b.id} value={b.id}>
                  {b.name || b.id}
                </option>
              ))}
            </select>
          )}
          <textarea
            aria-label={t("cowork.askQuestion")}
            value={question}
            onChange={(e) => setQuestion(e.target.value)}
            rows={4}
            className={input}
          />
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {failure}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={close}>
              {t("cowork.cancel")}
            </Button>
            <Button
              type="submit"
              disabled={busy || !chosen || question.trim() === ""}
            >
              {t("cowork.askSend")}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
