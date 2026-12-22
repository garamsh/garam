import { useRef, useState } from "react";

import { Button } from "../../ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "../../ui/dialog";
import { FLAT_SHADE } from "../env/design";
import { useEnv } from "../env/env";
import { rereadMarkdown, toMarkdown } from "../editor/markdown";
import type { Block } from "../port/model";
import { rebase } from "./rebase";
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
  const { t } = useEnv();
  return (
    <Dialog open={open} onOpenChange={(o) => !o && close()}>
      <DialogContent
        overlayClassName={FLAT_SHADE}
        className="sm:max-w-2xl"
        showCloseButton={false}
      >
        <Shut />
        <DialogHeader>
          <DialogTitle>{t("asMarkdown")}</DialogTitle>
          <DialogDescription className="sr-only">
            {t("asMarkdown")}
          </DialogDescription>
        </DialogHeader>
        <Body
          blocks={blocks}
          titleOf={titleOf}
          readOnly={readOnly}
          apply={(next) => {
            if (next) apply(next);
            close();
          }}
        />
      </DialogContent>
    </Dialog>
  );
}

// The text, for as long as the window is open. The page may go on
// changing behind it: what is applied is what the person changed of the
// lines they were shown, put onto the lines there are now.
function Body({
  blocks,
  titleOf,
  readOnly,
  apply,
}: {
  blocks: Block[];
  titleOf: (id: string) => string;
  readOnly: boolean;
  // Given nothing where the text was not changed.
  apply: (blocks?: Block[]) => void;
}) {
  const { t, viewer } = useEnv();
  const text = useRef<HTMLTextAreaElement>(null);
  const [shown] = useState(() => ({
    blocks,
    markdown: toMarkdown(blocks, titleOf),
  }));
  const done = () => {
    const field = text.current;
    if (!field || field.value === field.defaultValue) return apply();
    const made = rereadMarkdown(field.value, shown.blocks, titleOf, viewer);
    const page = (of: Block[]) => ({ title: "", blocks: of });
    apply(
      rebase(page(shown.blocks), { blocks: made }, page(blocks)).take("mine")
        .blocks,
    );
  };
  return (
    <>
      <textarea
        ref={text}
        readOnly={readOnly}
        defaultValue={shown.markdown}
        aria-label={t("asMarkdown")}
        className="h-80 w-full resize-none rounded-md bg-muted/50 p-3 font-mono text-sm outline-none"
      />
      {!readOnly && (
        <Button className="self-end" onClick={done}>
          {t("applyMarkdown")}
        </Button>
      )}
    </>
  );
}
