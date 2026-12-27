import { toMarkdown } from "@garam/design/cowork/editor/markdown";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";

import type { Written } from "../cowork/coworkKept";
import { useT } from "../i18n";
import type { Word } from "../messages.en";

// Asks before what Cowork could not keep is given up: by closing the app
// or by signing out. Writing of a page that can no longer take it is
// shown to be copied, and given up one at a time.
export function UnsavedDialog({
  open,
  about,
  goLabel,
  written,
  copy,
  stay,
  go,
  discarded,
}: {
  open: boolean;
  about: Word;
  goLabel: Word;
  written: Written[];
  copy: (text: string) => unknown;
  stay: () => void;
  go: () => void;
  // One of the written was given up.
  discarded: () => void;
}) {
  const t = useT();
  return (
    <AlertDialog open={open} onOpenChange={(next) => !next && stay()}>
      <AlertDialogContent>
        <AlertDialogTitle>{t("shell.unsaved.title")}</AlertDialogTitle>
        <AlertDialogDescription>{t(about)}</AlertDialogDescription>
        {written.map((one) => {
          const text = [one.title, toMarkdown(one.blocks, () => "")]
            .filter(Boolean)
            .join("\n\n");
          return (
            <div key={one.key} className="flex flex-col gap-2">
              <pre className="max-h-40 overflow-auto rounded bg-muted p-2 text-xs whitespace-pre-wrap">
                {text}
              </pre>
              <div className="flex justify-end gap-2">
                <Button variant="outline" size="sm" onClick={() => copy(text)}>
                  {t("shell.unsaved.copy")}
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    one.discard();
                    discarded();
                  }}
                >
                  {t("shell.unsaved.discard")}
                </Button>
              </div>
            </div>
          );
        })}
        <div className="flex justify-end gap-2">
          <AlertDialogCancel>{t("shell.unsaved.stay")}</AlertDialogCancel>
          <Button variant="destructive" onClick={go}>
            {t(goLabel)}
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}
