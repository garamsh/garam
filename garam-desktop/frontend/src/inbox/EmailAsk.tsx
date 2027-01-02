import { Button } from "@garam/design/ui/button";
import { hides, written } from "@garam/design/lib/hidden-marks";
import { useId, useState } from "react";

import type {
  Email,
  EmailAnswer,
  EmailFile,
  EmailSend,
} from "../core/botEmail";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import { Address, Attachments, Fact, Named, Words } from "./EmailParts";

// Why a send waits. garam may name more than this build knows.
const WHYS = {
  always_ask: "email.why.always_ask",
  not_sender: "email.why.not_sender",
  sender_unknown: "email.why.sender_unknown",
  reply_to_differs: "email.why.reply_to_differs",
  attachment: "email.why.attachment",
  read_others: "email.why.read_others",
} as const satisfies Record<string, Word>;

const whysOf = ({ why }: EmailSend): Word[] => {
  const known = why.flatMap((one) =>
    one in WHYS ? [WHYS[one as keyof typeof WHYS]] : [],
  );
  return known.length > 0 ? known : ["email.why.other"];
};

/**
 * An email the bot asked to send, whole and as it goes, and what the
 * person may press: one that waits goes or not, and one of which it is
 * not known whether it went is sent again or left.
 */
export function EmailAsk({
  send,
  emails,
  answer,
  save,
}: {
  send: EmailSend;
  // What came and went before it in the thread.
  emails: readonly Email[];
  // Told what was pressed. It is read again after either end.
  answer: (answer: EmailAnswer) => Promise<void>;
  save: (file: EmailFile) => Promise<void>;
}) {
  const t = useT();
  const id = useId();
  const [toReplyTo, setToReplyTo] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const choice = choiceOf(send, emails);
  const press = (pressed: EmailAnswer["answer"]) => {
    setBusy(true);
    setFailure(undefined);
    answer({
      answer: pressed,
      revision: send.revision,
      toReplyTo: pressed === "send" && !!choice && toReplyTo,
    })
      .catch((error: unknown) =>
        setFailure(t("email.answerFailed", { reason: message(error, t) })),
      )
      .finally(() => setBusy(false));
  };
  const button = (
    pressed: EmailAnswer["answer"],
    word: Word,
    variant: "default" | "outline",
  ) => (
    <Button
      variant={variant}
      className="h-9 rounded-row px-4 touch:min-h-11"
      aria-describedby={`${id}why`}
      disabled={busy}
      onClick={() => press(pressed)}
    >
      {t(word)}
    </Button>
  );
  const invisible =
    [
      send.from.name,
      send.from.address,
      send.replyTo,
      send.subject,
      ...send.to.map((one) => one.address),
      ...send.attachments.map((one) => one.name),
    ].some((one) => hides(one, false)) || hides(send.text);
  return (
    <div className="flex flex-col gap-3 rounded-lg border p-4 text-sm">
      {invisible && (
        <p className="text-xs font-semibold">{t("card.send.hidden")}</p>
      )}
      <dl className="flex flex-col gap-1">
        {choice ? (
          <fieldset disabled={busy} className="flex flex-col gap-1">
            <legend className="text-muted-foreground">{t("email.to")}</legend>
            {choice.pick.map((one, at) => (
              <label
                key={at}
                className="flex cursor-pointer items-start gap-2 touch:min-h-11"
              >
                <input
                  type="radio"
                  name={`${id}to`}
                  className="mt-0.5 size-4 shrink-0 accent-primary"
                  checked={toReplyTo === (at === 1)}
                  onChange={() => setToReplyTo(at === 1)}
                />
                <Address of={one} />
              </label>
            ))}
            {choice.rest.map((one) => (
              <Address key={one.address} of={one} />
            ))}
          </fieldset>
        ) : (
          <Fact name={t("email.to")}>
            {send.to.map((one) => (
              <p key={one.address}>
                <Address of={one} />
              </p>
            ))}
          </Fact>
        )}
        <Fact name={t("email.from")}>
          <Named of={send.from} />
        </Fact>
        <Fact name={t("email.subject")}>
          <Words text={send.subject || t("email.noSubject")} />
        </Fact>
        {send.attachments.length > 0 && (
          <Fact name={t("email.attachments")}>
            <Attachments
              files={send.attachments}
              of={{ email: "", send: send.id }}
              save={save}
            />
          </Fact>
        )}
      </dl>
      <Words text={send.text} />
      <div className="flex flex-wrap gap-2">
        {send.state === "waiting" ? (
          <>
            {button("send", "email.allow", "default")}
            {button("refuse", "email.deny", "outline")}
          </>
        ) : (
          <>
            {button("send_again", "email.sendAgain", "default")}
            {button("end", "email.end", "outline")}
          </>
        )}
      </div>
      <div id={`${id}why`} className="text-xs text-muted-foreground">
        {send.state === "waiting" && send.askedBy.length > 0 && (
          <p>
            {t("email.askedBy", {
              names: send.askedBy
                .map((name) => written(name) || t("botEmail.unnamed"))
                .join(", "),
            })}
          </p>
        )}
        {(send.state === "waiting"
          ? whysOf(send)
          : (["email.state.unclear"] as const)
        ).map((word) => (
          <p key={word}>{t(word)}</p>
        ))}
      </div>
      {failure && (
        <p role="alert" className="text-destructive">
          {failure}
        </p>
      )}
    </div>
  );
}

// Of one that waits where the sender's reply address differs: the
// sender's own address and that one, of which the person picks one, and
// whom else it goes to.
function choiceOf({ state, replyTo, to }: EmailSend, emails: readonly Email[]) {
  if (state !== "waiting" || !replyTo || to.length === 0) return undefined;
  const answered = emails.findLast((one) => one.replyTo?.address === replyTo);
  const from = answered?.from.address.toLowerCase();
  const own = to.find((one) => one.address.toLowerCase() === from) ?? to[0]!;
  return {
    pick: [own, answered?.replyTo ?? { address: replyTo, ascii: "" }] as const,
    rest: to.filter((one) => one !== own),
  };
}
