import { useRef } from "react";

import { Button } from "../../ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "../../ui/dialog";
import { useEnv } from "../env/env";
import { fromMarkdown, toMarkdown } from "../editor/markdown";
import type { Block } from "../port/model";
import { Shut } from "./shut";

// The body as the Markdown text the server keeps: shown, and written
// back into the page when changed, so the mapping can be checked.
export function MarkdownView({
  blocks,
  titleOf,
  open,
  close,
  readOnly,
  apply,
}: {
  blocks: Block[];
  // The title of a page a line points at.
  titleOf: (id: string) => string;
  open: boolean;
  close: () => void;
  readOnly: boolean;
  apply: (blocks: Block[]) => void;
}) {
  const { t, viewer } = useEnv();
  const text = useRef<HTMLTextAreaElement>(null);
  return (
    <Dialog open={open} onOpenChange={(o) => !o && close()}>
      <DialogContent className="sm:max-w-2xl" showCloseButton={false}>
        <Shut />
        <DialogHeader>
          <DialogTitle>{t("asMarkdown")}</DialogTitle>
          <DialogDescription className="sr-only">
            {t("asMarkdown")}
          </DialogDescription>
        </DialogHeader>
        <textarea
          ref={text}
          readOnly={readOnly}
          defaultValue={toMarkdown(blocks, titleOf)}
          aria-label={t("asMarkdown")}
          className="h-80 w-full resize-none rounded-md bg-muted/50 p-3 font-mono text-sm outline-none"
        />
        {!readOnly && (
          <Button
            className="self-end"
            onClick={() => {
              apply(fromMarkdown(text.current?.value ?? "", viewer));
              close();
            }}
          >
            {t("applyMarkdown")}
          </Button>
        )}
      </DialogContent>
    </Dialog>
  );
}
