import { Marked } from "@garam/design/chat/card/marked";
import { sizeOf } from "@garam/design/cowork/files/size";
import { Button } from "@garam/design/ui/button";
import { type ReactNode, useState } from "react";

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

/** The words of an email, as text alone: no link in them is followed. */
export function Words({ text }: { text: string }) {
  return (
    <div
      dir="auto"
      className="wrap-anywhere whitespace-pre-wrap [unicode-bidi:isolate]"
    >
      <Marked text={text} />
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
