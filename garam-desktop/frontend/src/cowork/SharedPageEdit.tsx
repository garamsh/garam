import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@garam/design/ui/dialog";
import { Textarea } from "@garam/design/ui/textarea";
import { useState } from "react";

import { useT } from "../i18n";
import { message } from "../lib/message";

// Changes the body of a copy shared with the person to edit, over the
// version it was written from. The field follows the page until the
// person writes in it, and what they wrote stays through a refusal, a
// later version or the loss of their right.
export function SharedPageEdit({
  name,
  body,
  version,
  mayEdit,
  save,
  close,
}: {
  name: string;
  body: string;
  version: number;
  mayEdit: boolean;
  // Writes the body over version, and reads the page again where that
  // is refused.
  save: (body: string, version: number) => Promise<void>;
  close: () => void;
}) {
  const t = useT();
  const [written, setWritten] = useState<{ text: string; over: number }>();
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<string>();
  const moved = written !== undefined && written.over !== version;
  const submit = async () => {
    setSaving(true);
    setFailure(undefined);
    try {
      await save(written?.text ?? body, written?.over ?? version);
      close();
    } catch (error) {
      setFailure(message(error, t));
      setSaving(false);
    }
  };
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent
        className="max-w-2xl gap-3"
        // A press outside would drop what was written.
        onInteractOutside={(e) => written && e.preventDefault()}
      >
        <DialogTitle>{name}</DialogTitle>
        <DialogDescription className="sr-only">
          {t("cowork.edit")}
        </DialogDescription>
        <Textarea
          aria-label={t("cowork.editBody")}
          rows={14}
          maxLength={131072}
          value={written?.text ?? body}
          onChange={(e) => {
            const text = e.target.value;
            setWritten((was) => ({ text, over: was?.over ?? version }));
          }}
        />
        {(!mayEdit || moved) && (
          <p role="alert" className="text-xs text-danger">
            {t(mayEdit ? "cowork.sharedMoved" : "cowork.sharedNoEdit")}
          </p>
        )}
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={close}>
            {t("cowork.cancel")}
          </Button>
          <Button
            disabled={saving || !mayEdit || moved}
            onClick={() => void submit()}
          >
            {t("cowork.save")}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
