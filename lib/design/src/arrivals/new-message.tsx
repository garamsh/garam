import { useEffect, useState } from "react";

import { useHeld, useHeldAct } from "../hooks/use-held";
import { Button } from "../ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "../ui/popover";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../ui/select";
import { Textarea } from "../ui/textarea";
import { SpaceBadge } from "./badge";
import { useEnv } from "./env";
import { Face } from "./face";
import type { Composing, Recipient } from "./port";

const DRAFT = { org: "", screen: "arrivalsNewMessage" };

/**
 * The small window a new message is written in, hung from its button in
 * the list's head. It offers only whom a message reaches, and what was
 * written stays until it is sent or given up.
 */
export function NewMessage({
  compose,
  open,
  setOpen,
}: {
  compose: Composing;
  // Held by the screen, which draws the button in one of two places.
  open: boolean;
  setOpen: (open: boolean) => void;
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
    if (!open) return;
    let gone = false;
    compose.recipients().then(
      (read) => !gone && setPeople(read),
      (error: unknown) => !gone && setUnread(why(error)),
    );
    return () => {
      gone = true;
    };
  }, [open, compose, why]);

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
          setOpen(false);
        }),
      why,
    );
  };

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        // A failure of the last read is not said over the next one.
        if (next) setUnread(undefined);
        setOpen(next);
      }}
    >
      <PopoverTrigger asChild>
        <Button variant="outline" className="h-9 rounded-row px-3.5 text-sm">
          {t("arrivals.new")}
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align="start"
        alignOffset={-8}
        sideOffset={20}
        aria-label={t("arrivals.new")}
        className="max-h-(--radix-popover-content-available-height) w-120 max-w-[calc(100vw-2rem)] overflow-y-auto px-6 pt-5 pb-6"
      >
        <h2 className="text-lg font-title">{t("arrivals.new")}</h2>
        <span aria-hidden className="mt-4 mb-1 block text-sm font-choice">
          {t("arrivals.new.to")}
        </span>
        <Select
          value={to?.id ?? ""}
          onValueChange={(id) => write((was) => ({ ...was, to: id }))}
        >
          <SelectTrigger
            aria-label={t("arrivals.new.to")}
            className="w-full rounded-row pl-3 data-[size=default]:h-10"
          >
            <SelectValue />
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
        {people?.length === 0 && (
          <p className="mt-2 text-sm text-muted-foreground">
            {t("arrivals.new.noOne")}
          </p>
        )}
        <span aria-hidden className="mt-4 mb-1 block text-sm font-choice">
          {t("arrivals.new.text")}
        </span>
        <Textarea
          value={written.body}
          aria-label={t("arrivals.new.text")}
          className="h-30 rounded-row px-3 py-2 text-sm leading-6 dark:bg-transparent"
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
        {to?.bot && (
          <p className="mt-2.5 text-sm text-muted-foreground">
            {t("arrivals.new.botReadsLater", { name: to.name })}
          </p>
        )}
        {(failure ?? unread) && (
          <p role="alert" className="mt-3 text-sm text-danger">
            {failure ?? unread}
          </p>
        )}
        <div className="mt-6 flex justify-end gap-2">
          <Button
            variant="outline"
            className="h-9 rounded-row px-4 text-sm"
            onClick={() => {
              drop();
              setOpen(false);
            }}
          >
            {t("arrivals.new.cancel")}
          </Button>
          <Button
            className="h-9 rounded-row px-4 text-sm font-semibold"
            disabled={!ready}
            aria-busy={busy}
            onClick={send}
          >
            {t("arrivals.new.send")}
          </Button>
        </div>
      </PopoverContent>
    </Popover>
  );
}
