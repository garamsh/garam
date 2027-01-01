import { useEffect, useState } from "react";

import { useHeld, useHeldAct } from "../hooks/use-held";
import {
  chipClass,
  ChipRow,
  ComposeText,
  ComposeWindow,
} from "../components/compose-window";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../ui/select";
import { SpaceBadge } from "./badge";
import { useEnv } from "./env";
import { Face } from "./face";
import type { Composing, Recipient } from "./port";

const DRAFT = { org: "", screen: "arrivalsNewMessage" };

/**
 * The window a new message is written in, open while it is mounted. It
 * offers only whom a message reaches, and what was written stays until
 * it is sent or given up.
 */
export function NewMessage({
  compose,
  close,
}: {
  compose: Composing;
  close: () => void;
}) {
  const { t, why } = useEnv();
  const [people, setPeople] = useState<readonly Recipient[]>();
  const [unread, setUnread] = useState<string>();
  const [written, write, drop] = useHeld(DRAFT, { to: "", body: "" });
  const [{ busy, failure }, act] = useHeldAct({
    ...DRAFT,
    screen: "arrivalsNewMessageSend",
  });

  // Read each time the window opens, as whom it reaches changes.
  useEffect(() => {
    let gone = false;
    compose.recipients().then(
      (read) => !gone && setPeople(read),
      (error: unknown) => !gone && setUnread(why(error)),
    );
    return () => {
      gone = true;
    };
  }, [compose, why]);

  // One who is no longer reached is chosen no longer.
  const to = people?.find((one) => one.id === written.to);
  const ready = !!to && written.body.trim() !== "" && !busy;
  const send = () => {
    if (!ready) return;
    const sent = written;
    act(
      () =>
        compose.send(sent.to, sent.body).then(() => {
          drop();
          close();
        }),
      why,
    );
  };

  return (
    <ComposeWindow
      label={t("arrivals.new")}
      close={close}
      cancel={{
        label: t("arrivals.new.cancel"),
        run: () => {
          drop();
          close();
        },
      }}
      submit={{
        label: t("arrivals.new.send"),
        run: send,
        disabled: !ready,
        busy,
      }}
    >
      <ComposeText
        alone
        autoFocus
        value={written.body}
        aria-label={t("arrivals.new.text")}
        placeholder={t("arrivals.new.text")}
        onChange={(event) => {
          const body = event.target.value;
          write((was) => ({ ...was, body }));
        }}
        onKeyDown={(event) => {
          // An Enter that ends an input method's composition, as in
          // Korean, sends nothing.
          if (
            event.key !== "Enter" ||
            event.shiftKey ||
            event.nativeEvent.isComposing
          )
            return;
          event.preventDefault();
          send();
        }}
      />
      <ChipRow>
        <Select
          value={to?.id ?? ""}
          onValueChange={(id) => write((was) => ({ ...was, to: id }))}
        >
          <SelectTrigger
            aria-label={t("arrivals.new.to")}
            className={chipClass(!!to)}
          >
            <SelectValue placeholder={t("arrivals.new.to")} />
          </SelectTrigger>
          <SelectContent>
            {people?.map((one) => (
              <SelectItem key={one.id} value={one.id}>
                <Face sender={one} size={24} />
                {one.name}
                {one.space && <SpaceBadge space={one.space} />}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </ChipRow>
      {people?.length === 0 && (
        <p className="px-6 pb-3 text-sm text-muted-foreground">
          {t("arrivals.new.noOne")}
        </p>
      )}
      {(failure ?? unread) && (
        <p role="alert" className="px-6 pb-3 text-sm text-danger">
          {failure ?? unread}
        </p>
      )}
    </ComposeWindow>
  );
}
