import { Marked } from "@garam/design/chat/card/marked";
import { sizeOf } from "@garam/design/cowork/files/size";
import { Button } from "@garam/design/ui/button";
import { memo, type ReactNode, useState } from "react";

import type { EmailAttachment, EmailFile, Mailbox } from "../core/botEmail";
import { useT } from "../i18n";
import { message } from "../lib/message";

/** An address in full, with its ASCII form where that differs. */
export function Address({ of }: { of: Pick<Mailbox, "address" | "ascii"> }) {
  return (
    <bdi className="wrap-anywhere">
      <Marked text={of.address} lines={false} />
      {of.ascii && <> ({of.ascii})</>}
    </bdi>
  );
}

/** A name as its owner gives it, and the address it is of. */
export function Named({ of }: { of: Mailbox }) {
  return (
    <>
      {of.name && (
        <>
          <bdi className="wrap-anywhere">
            <Marked text={of.name} lines={false} />
          </bdi>{" "}
        </>
      )}
      <Address of={of} />
    </>
  );
}

/** An address as two are compared: its ASCII form, in lower case. */
export const keyOf = ({ address, ascii }: Pick<Mailbox, "address" | "ascii">) =>
  (ascii || address).toLowerCase();

/**
 * The words of an email, as text alone: no link in them is followed. A
 * thread is read again and again, and a long text is not drawn each time.
 */
export const Words = memo(function Words({ text }: { text: string }) {
  return (
    <div
      dir="auto"
      className="wrap-anywhere whitespace-pre-wrap [unicode-bidi:isolate]"
    >
      <Marked text={text} />
    </div>
  );
});

// How much of an email that came is drawn before it is unfolded.
const LINES = 60;
const LETTERS = 4_000;

/** Words that fold where they are very long. What is yet to go never does. */
export function LongWords({ text }: { text: string }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const start = text
    .split("\n", LINES)
    .join("\n")
    .slice(0, LETTERS)
    // Not between the two halves of one letter.
    .replace(/[\ud800-\udbff]$/, "");
  if (start.length === text.length) return <Words text={text} />;
  return (
    <div className="flex flex-col items-start gap-1">
      <Words text={open ? text : start} />
      <Button
        variant="link"
        className="h-auto p-0 text-sm touch:min-h-11"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {t(open ? "email.showLess" : "email.showAll")}
      </Button>
    </div>
  );
}

/** One thing said of an email, by its name. */
export function Fact({
  name,
  children,
}: {
  name: string;
  children: ReactNode;
}) {
  return (
    <div className="flex gap-2">
      <dt className="shrink-0 text-muted-foreground">{name}</dt>
      <dd className="min-w-0">{children}</dd>
    </div>
  );
}

/** The files of an email. One is saved where the person chooses. */
export function Attachments({
  files,
  of,
  save,
}: {
  files: readonly EmailAttachment[];
  of: Pick<EmailFile, "email" | "send">;
  save: (file: EmailFile) => Promise<void>;
}) {
  const t = useT();
  const [failure, setFailure] = useState<string>();
  const press = (file: EmailAttachment) => {
    setFailure(undefined);
    save({ ...of, attachment: file.id, name: file.name }).catch(
      (error: unknown) =>
        setFailure(t("email.saveFailed", { reason: message(error, t) })),
    );
  };
  return (
    <>
      <ul aria-label={t("email.attachments")} className="flex flex-col gap-1">
        {files.map((file) => (
          <li key={file.id} className="flex flex-wrap items-center gap-x-2">
            {file.kept ? (
              <Button
                variant="link"
                className="h-auto min-w-0 shrink p-0 text-sm whitespace-normal touch:min-h-11"
                aria-label={t("email.save", { name: file.name })}
                onClick={() => press(file)}
              >
                <bdi className="wrap-anywhere">
                  <Marked text={file.name} lines={false} />
                </bdi>
              </Button>
            ) : (
              <bdi className="wrap-anywhere">
                <Marked text={file.name} lines={false} />
              </bdi>
            )}
            <span className="text-xs text-muted-foreground">
              {file.kept ? sizeOf(file.size) : t("email.notKept")}
            </span>
          </li>
        ))}
      </ul>
      {failure && (
        <p role="alert" className="text-xs text-destructive">
          {failure}
        </p>
      )}
    </>
  );
}
