import { InboxLetter } from "@garam/design/inbox/reading";

import type { OrgMail } from "../core/orgMail";
import type { Sent } from "../core/hub";
import { Markdown } from "../components/Markdown";
import { useFormat } from "../i18n";

// When a letter was sent, to the minute, as the web says it.
const toMinute: Intl.DateTimeFormatOptions = {
  year: "numeric",
  month: "short",
  day: "numeric",
  hour: "numeric",
  minute: "2-digit",
};

// An organization's mail to every member: what it said.
export function OrgMailRead({ mail }: { mail: OrgMail }) {
  const format = useFormat();
  return (
    <InboxLetter
      subject={mail.subject}
      when={format.dateTime(mail.sentAt, toMinute)}
    >
      <Markdown text={mail.body} />
    </InboxLetter>
  );
}

// A bot's answer in Chat: what it said. A notification is answered
// where it happened.
export function Answer({ last }: { last: Sent }) {
  const format = useFormat();
  return (
    <InboxLetter when={format.dateTime(last.sentAt, toMinute)}>
      <Markdown text={last.body} />
    </InboxLetter>
  );
}
