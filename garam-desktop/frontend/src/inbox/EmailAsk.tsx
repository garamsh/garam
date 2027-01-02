import { Button } from "@garam/design/ui/button";
import { hides, written } from "@garam/design/lib/hidden-marks";
import { useEffect, useId, useRef, useState } from "react";

import type {
  Email,
  EmailAnswer,
  EmailFile,
  EmailParty,
  EmailSend,
} from "../core/botEmail";
import { useT } from "../i18n";
import type { Word } from "../messages.en";
import { Address, Attachments, Fact, keyOf, Named, Words } from "./EmailParts";
import { emailWhy } from "./emailWhy";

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
 * not known whether it went is sent again or left. To anybody but who
 * answers for the email it offers no press.
 */
export function EmailAsk({
  send,
  emails,
  responsible,
  answer,
  save,
}: {
  send: EmailSend;
  // What came and went before it in the thread.
  emails: readonly Email[];
  // Nobody is named where it is null, and it was not read where it is
  // absent.
  responsible?: EmailParty | null;
  // Told what was pressed. It is read again after either end.
  answer: (answer: EmailAnswer) => Promise<void>;
  save: (file: EmailFile) => Promise<void>;
}) {
  const t = useT();
  const id = useId();
  const mine = !!responsible?.you;
  // The revision whose reply address was picked: a pick is of what was
  // shown.
  const [picked, setPicked] = useState<number>();
  const toReplyTo = picked === send.revision;
  const [pressing, setPressing] = useState(false);
  // What was shown as a press ended. It takes no other until it is read
  // again, and each read gives an object of its own.
  const [old, setOld] = useState<EmailSend>();
  const shown = useRef(send);
  useEffect(() => {
    shown.current = send;
  }, [send]);
  const busy = pressing || old === send;
  const [failure, setFailure] = useState<string>();
  const choice = mine ? choiceOf(send, emails) : undefined;
  const press = (pressed: EmailAnswer["answer"]) => {
    setPressing(true);
    setFailure(undefined);
    answer({
      answer: pressed,
      revision: send.revision,
      toReplyTo: pressed === "send" && !!choice && toReplyTo,
    })
      .catch((error: unknown) =>
        setFailure(emailWhy(error, t)),
      )
      .finally(() => {
        setOld(shown.current);
        setPressing(false);
      });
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
                  onChange={() =>
                    setPicked(at === 1 ? send.revision : undefined)
                  }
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
      {mine ? (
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
      ) : (
        <p>
          {responsible
            ? t("email.answers", {
                name: written(responsible.name) || t("botEmail.unnamed"),
              })
            : t(
                responsible === null
                  ? "email.answersNobody"
                  : "email.answersUnread",
              )}
        </p>
      )}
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
// whom else it goes to. garam puts the reply address in the place of the
// From it answers, so where it is not plain which one that is there is
// nothing to pick.
function choiceOf({ state, replyTo, to }: EmailSend, emails: readonly Email[]) {
  if (state !== "waiting" || !replyTo) return undefined;
  const asked = replyTo.toLowerCase();
  const answered = emails.filter(
    (one) =>
      !one.out &&
      one.replyTo &&
      [one.replyTo.address.toLowerCase(), keyOf(one.replyTo)].includes(asked),
  );
  const senders = new Set(answered.map((one) => keyOf(one.from)));
  const own = to.find((one) => senders.has(keyOf(one)));
  if (senders.size !== 1 || !own) return undefined;
  return {
    pick: [own, answered[0]!.replyTo!] as const,
    rest: to.filter((one) => one !== own),
  };
}
