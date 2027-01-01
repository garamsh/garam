import { MessageBox } from "@garam/design/chat/message-box";
import {
  CHAT_FACE,
  chatColumn,
  chatFoot,
  chatHead,
} from "@garam/design/chat/shape";
import { ChatTranscript, type ChatLine } from "@garam/design/chat/transcript";
import { Button } from "@garam/design/ui/button";
import { ClockIcon } from "lucide-react";
import {
  type Dispatch,
  type SetStateAction,
  useCallback,
  useEffect,
  useState,
} from "react";

import type * as app from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { MessagesLoading } from "../components/Loading";
import { Markdown, plainText } from "../components/Markdown";
import { StarButton } from "../components/StarButton";
import type { RemoteFarCalls } from "../core/remote";
import { useFormat, useT } from "../i18n";
import { message } from "../lib/message";
import { useWindowInUse } from "../lib/useWindowInUse";
import { FarCard, SendWaits } from "./FarCard";
import { FarPlace, FarStatusFace } from "./FarFace";
import { Named } from "./Named";
import { atDate, ga, isolated, type FarBot } from "./useFars";
import { NewBelow } from "../components/NewBelow";
import { useFollow } from "../components/useFollow";

// How often an open chat is asked for, which keeps its PC saying what
// changes in it.
const ASK_EVERY_MS = 30_000;
// How near the foot a view counts as at the end, in pixels.
const AT_END = 80;

// A chat with a bot of another PC. What shows is what that PC said, with
// what was said from here and its chat does not yet show.
export function FarConversation({
  calls,
  of,
  draft,
  setDraft,
}: {
  calls: RemoteFarCalls;
  of: FarBot;
  draft: string;
  setDraft: Dispatch<SetStateAction<string>>;
}) {
  const t = useT();
  const format = useFormat();
  const { pc, bot } = of;
  const [chat, setChat] = useState<app.RemoteFarChat>();
  const [failure, setFailure] = useState<string>();
  const [sending, setSending] = useState(false);
  // The cards pressed here, by id.
  const [pressed, setPressed] = useState<ReadonlySet<string>>(new Set());
  const failed = useCallback(
    (error: unknown) =>
      setFailure(t("far.failed", { reason: message(error, t) })),
    [t],
  );
  // A chat not begun has no id, and nothing of it to ask for.
  const id = bot.Chat;
  useEffect(() => {
    let left = false;
    const take = (got: app.RemoteFarChat) => {
      if (!left) setChat(got);
    };
    const ask = () => void calls.open(pc.ID, id, bot.ID).then(take, failed);
    ask();
    const timer = setInterval(ask, ASK_EVERY_MS);
    const off = calls.onChange(
      () => void calls.held(pc.ID, id, bot.ID).then(take, failed),
    );
    return () => {
      left = true;
      clearInterval(timer);
      off();
    };
  }, [calls, pc.ID, id, bot.ID, failed]);

  const items = chat?.Items ?? [];
  const wrote = chat?.Wrote ?? [];
  const inUse = useWindowInUse();
  const last = items.at(-1)?.Place;
  useEffect(() => {
    if (inUse && id && bot.Unread && last !== undefined)
      void calls.read(pc.ID, id, last).catch(() => {});
  }, [calls, pc.ID, id, bot.Unread, last, inUse]);

  const newest = items.at(-1);
  const { pane, end, follow, onScroll, unseen } = useFollow(
    items.length + wrote.length
      ? `${newest?.ID ?? ""}/${wrote.length}`
      : undefined,
    !!newest && !newest.Mine,
    AT_END,
  );

  const act = (call: Promise<void>) => {
    setFailure(undefined);
    call.catch(failed);
  };
  const send = () => {
    const words = draft;
    if (sending || !words.trim()) return;
    setSending(true);
    setFailure(undefined);
    calls
      .write(pc.ID, id, bot.ID, words)
      .then(
        // What was typed meanwhile stays.
        () => {
          setDraft((now) => (now === words ? "" : now));
          follow();
        },
        failed,
      )
      .finally(() => setSending(false));
  };

  const stamped = (at: number) => {
    const date = atDate(at);
    const sentAt = date.toISOString();
    return {
      sentAt,
      time: format.time(sentAt, { hour: "numeric", minute: "2-digit" }),
      title: format.dateTime(sentAt, { dateStyle: "long", timeStyle: "short" }),
      dayKey: date.toDateString(),
      day: format.date(sentAt, { month: "long", day: "numeric" }),
      today: date.toDateString() === new Date().toDateString(),
    };
  };
  // A line for what stays on that PC carries no time: it stands on the day
  // of what was said next to it, and on none where nothing was.
  const stampedLine = (index: number) => {
    const near =
      items.slice(0, index).findLast((one) => !one.Kept) ??
      items.slice(index).find((one) => !one.Kept);
    return near ? stamped(near.At) : { ...stamped(0), day: "", today: true };
  };
  const lines: ChatLine[] = [
    ...items.map((item, index): ChatLine => {
      const card = item.Card;
      const answers = wrote.filter((one) => card && one.Card === card.ID);
      // A press that PC did not take may be made again.
      const failedPress = answers.find(
        (one) => one.State === "refused" || one.State === "undelivered",
      );
      return {
        ...(item.Kept ? stampedLine(index) : stamped(item.At)),
        id: item.ID,
        note: item.Kept,
        mine: item.Mine,
        name: bot.Name,
        body: item.Kept ? (
          <Named word="far.kept" name={pc.Name} />
        ) : item.Mine ? (
          <span className="whitespace-pre-wrap">{item.Text}</span>
        ) : (
          <Markdown text={item.Text} />
        ),
        text: item.Text || undefined,
        quote: item.Quoted ? { text: plainText(item.Quoted) } : undefined,
        under: (item.Cut || item.Files > 0 || card || item.SendWaits) && (
          <div className="flex w-full flex-col items-start gap-1">
            {item.Cut && (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="-ml-2 text-muted-foreground"
                onClick={() => act(calls.rest(pc.ID, id, item.ID))}
              >
                {t("far.rest")}
              </Button>
            )}
            {item.Files > 0 && (
              <p className="text-xs text-muted-foreground">
                <Named
                  word={item.Files === 1 ? "far.filesOne" : "far.files"}
                  name={pc.Name}
                  values={{ count: item.Files }}
                />
              </p>
            )}
            {card && (
              <FarCard
                card={card}
                name={pc.Name}
                pressed={
                  answers.some(
                    (one) =>
                      one.State === "waiting" || one.State === "received",
                  ) ||
                  (pressed.has(card.ID) && !failedPress)
                }
                press={(pick) => {
                  setPressed((held) => new Set(held).add(card.ID));
                  setFailure(undefined);
                  calls
                    .answer(pc.ID, card.ID, card.Digest, pick)
                    .catch((error) => {
                      setPressed((held) => {
                        const next = new Set(held);
                        next.delete(card.ID);
                        return next;
                      });
                      failed(error);
                    });
                }}
              />
            )}
            {item.SendWaits && <SendWaits name={pc.Name} />}
            {card?.Open && failedPress && (
              <p role="status" className="text-xs text-muted-foreground">
                <Named
                  word={
                    failedPress.State === "refused"
                      ? "far.refused"
                      : "far.undelivered"
                  }
                  name={pc.Name}
                  values={{ ga: ga(pc.Name) }}
                />
              </p>
            )}
          </div>
        ),
      };
    }),
    // Words said from here; a press shows on its card.
    ...wrote
      .filter((one) => !one.Card && one.State !== "taken_back")
      .map((one): ChatLine => ({
        ...stamped(one.At),
        id: one.ID,
        mine: true,
        name: bot.Name,
        body: <span className="whitespace-pre-wrap">{one.Text}</span>,
        under: one.State !== "received" && (
          <p
            role="status"
            className="flex items-center justify-end gap-1.5 text-xs text-muted-foreground"
          >
            {one.State === "waiting" ? (
              <>
                <ClockIcon aria-hidden className="size-3.5 shrink-0" />
                {pc.On ? (
                  t("far.sending")
                ) : (
                  <span>
                    <Named
                      word="far.willSend"
                      name={pc.Name}
                      values={{ ga: ga(pc.Name) }}
                    />
                  </span>
                )}
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="-mr-2 font-semibold text-foreground"
                  onClick={() => act(calls.takeBack(pc.ID, one.ID))}
                >
                  {t("far.takeBack")}
                </Button>
              </>
            ) : (
              <span>
                <Named
                  word={
                    one.State === "refused" ? "far.refused" : "far.undelivered"
                  }
                  name={pc.Name}
                  values={{ ga: ga(pc.Name) }}
                />
              </span>
            )}
          </p>
        ),
      })),
  ];

  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <header className={`${chatHead} justify-between`}>
        <div className="flex min-w-0 flex-1 items-center gap-3">
          <FarStatusFace of={of} size={CHAT_FACE} />
          <div className="flex min-w-0 flex-1 flex-col gap-0.5">
            <h1 className="truncate text-sm leading-5 font-semibold">
              <bdi>{bot.Name}</bdi>
            </h1>
            <p className="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
              <FarPlace of={of} />
            </p>
          </div>
        </div>
        <StarButton kind="chat" id={of.id} name={bot.Name} />
      </header>
      <div
        className="min-h-0 flex-1 overflow-y-auto px-4"
        ref={pane}
        onScroll={onScroll}
      >
        <div className={chatColumn}>
          {!chat && !failure && <MessagesLoading />}
          {chat?.Older && (
            <Button
              type="button"
              variant="ghost"
              className="self-center text-muted-foreground"
              onClick={() => act(calls.older(pc.ID, id))}
            >
              {t("far.older")}
            </Button>
          )}
          {chat && lines.length === 0 && (
            <p className="text-sm text-muted-foreground">
              {t("conversation.empty")}
            </p>
          )}
          <ChatTranscript
            lines={lines}
            copy={{
              label: t("transcript.copy"),
              write: (text) => navigator.clipboard.writeText(text),
            }}
            direct
          />
          {chat?.Working && pc.On && (
            <p role="status" className="text-xs text-muted-foreground">
              {chat.Doing || t("work.working")}
            </p>
          )}
          <div ref={end} />
        </div>
      </div>
      <div className={chatFoot}>
        <div className="flex w-full flex-col gap-2">
          {unseen && <NewBelow go={follow} />}
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {failure}
            </p>
          )}
          <form
            onSubmit={(event) => {
              event.preventDefault();
              send();
            }}
          >
            <MessageBox
              autoFocus
              aria-label={t("conversation.messageTo", {
                name: isolated(bot.Name),
              })}
              placeholder={t("conversation.messageTo", {
                name: isolated(bot.Name),
              })}
              value={draft}
              onChange={(event) => setDraft(event.target.value)}
              send={{
                label: t("conversation.send"),
                title: t("conversation.send"),
                disabled: sending || !draft.trim(),
              }}
            />
          </form>
        </div>
      </div>
    </div>
  );
}
