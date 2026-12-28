import { useState } from "react";

import { Input } from "../ui/input";
import { useEnv } from "./env";

// One line, sent by Enter. What did not go stays in the box.
export function CommentBox({
  send,
  sent,
}: {
  send: (body: string) => Promise<void>;
  sent: () => void;
}) {
  const { t, why } = useEnv();
  const [body, setBody] = useState("");
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useState<string>();
  const submit = async () => {
    const said = body.trim();
    if (!said || sending) return;
    setSending(true);
    setFailed(undefined);
    try {
      await send(said);
      setBody("");
      sent();
    } catch (error) {
      setFailed(why(error));
    } finally {
      setSending(false);
    }
  };
  return (
    <>
      <Input
        aria-label={t("taskPages.comment")}
        placeholder={t("taskPages.comment")}
        value={body}
        readOnly={sending}
        aria-busy={sending}
        className="mt-2 h-11 shrink-0 rounded-row px-3 text-sm read-only:opacity-50 dark:bg-transparent"
        onChange={(event) => setBody(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === "Enter" && !event.nativeEvent.isComposing)
            void submit();
        }}
      />
      {failed && (
        <p role="alert" className="mt-2 text-sm text-danger">
          {failed}
        </p>
      )}
    </>
  );
}
