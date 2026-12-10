import { Button } from "@garam/design/ui/button";
import { Textarea } from "@garam/design/ui/textarea";
import { useState } from "react";

import { message } from "./message";

// A mail being written. The draft stays until the core has taken it.
export function MailForm({
  label,
  send,
}: {
  label: string;
  send: (body: string) => Promise<void>;
}) {
  const [draft, setDraft] = useState("");
  const [sending, setSending] = useState(false);
  const [sent, setSent] = useState(false);
  const [failure, setFailure] = useState<string>();
  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    setSending(true);
    setSent(false);
    setFailure(undefined);
    send(draft).then(
      () => {
        // What was typed meanwhile stays.
        setDraft((now) => (now === draft ? "" : now));
        setSending(false);
        setSent(true);
      },
      (error) => {
        setFailure(`Couldn’t send the mail: ${message(error)}`);
        setSending(false);
      },
    );
  };
  return (
    <form onSubmit={submit} className="flex flex-col items-end gap-2">
      <Textarea
        aria-label={label}
        placeholder={label}
        value={draft}
        onChange={(event) => {
          setDraft(event.target.value);
          setSent(false);
        }}
        className="max-h-60 min-h-20"
      />
      {failure && (
        <p role="alert" className="self-start text-xs text-danger">
          {failure}
        </p>
      )}
      <div className="flex items-center gap-3">
        {sent && (
          <span role="status" className="text-xs text-muted-foreground">
            Mail sent
          </span>
        )}
        <Button type="submit" disabled={sending || !draft.trim()}>
          Send mail
        </Button>
      </div>
    </form>
  );
}
