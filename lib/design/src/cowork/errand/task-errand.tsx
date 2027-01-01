import { useCallback, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

import { inboxHeadAction } from "../../components/inbox";
import type { AnsweredLook } from "../../lib/bot-look";
import { useEnv } from "../env/env";
import { lengthOf, MAX_ANSWER } from "../task/draft";
import { Composer } from "../window/composer";
import { useUnsent } from "../window/unsent";
import { AssignMenu } from "./assign-menu";
import type { ErrandFaceOf } from "./face";
import { ErrandLine } from "./line";
import type {
  AssignBot,
  Errand,
  ErrandAnswerDraft,
  ErrandPerson,
} from "./model";
import { ErrandQuestionCard } from "./question-card";
import { type ErrandT, whyUnavailable } from "./words";
import { ErrandWrote } from "./wrote";

// A bot of the person's own as the app's server lists it.
export interface ErrandBot {
  id: string;
  name: string;
  // The name of the PC it runs on.
  pc?: string;
  status?: string;
  off?: boolean;
  // Why it can do no task now, as the app says it to the person.
  unable?: string;
  // Its owner paused it, which `resume` ends.
  paused?: boolean;
  // Its machine is still finding out whether it can.
  checking?: boolean;
  // Present while it waits for a sign-in, with the button that leads
  // there.
  signIn?: { label: string; open: () => void };
  look?: AnsweredLook | null;
}

// What this machine knows of a bot it runs itself.
export interface OwnBot {
  id: string;
  name: string;
  // Absent where nobody gave it one.
  role?: string;
  engine?: string;
}

// The calls on one task's errand. A refusal is thrown with the server's
// `code`, and a call that never answers is the app's to give up on.
export interface ErrandPort {
  // Kept the same between renders: the list is read again when it changes.
  bots: () => Promise<ErrandBot[]>;
  assign: (bot: string) => Promise<unknown>;
  release: () => Promise<unknown>;
  answer: (
    errand: string,
    question: string,
    draft: ErrandAnswerDraft,
  ) => Promise<unknown>;
  restart: (errand: string, run: number) => Promise<unknown>;
  // Starts a bot of this machine's its owner paused, by the name the
  // errand gives.
  resume?: (name: string) => Promise<unknown>;
  // Why the run ended without a word of the bot's, as the app says it to
  // the person, where this machine knows.
  stopped?: (errand: string, run: number) => Promise<string | undefined>;
  // The person's own words the question of the bot asks to copy into the
  // task, where this machine keeps them.
  passage?: (bot: string, question: string) => Promise<string | undefined>;
}

// The move a bot made on an errand that is over: its note is the
// result, written for the assignee.
export interface ErrandWriting {
  by: ErrandPerson;
  for: ErrandPerson;
  // When, as the app writes times.
  at: string;
  note?: string;
}

// How often the bots are read again while one is held back or looked at:
// the person may have just done what it waits for.
const LOOK_EVERY = 5000;

// The engine that does a task given to a bot; the others take none yet.
const ERRAND_ENGINE = "claude-code";
const ENGINES: Record<string, string> = {
  codex: "Codex",
  opencode: "OpenCode",
};

// The bots last picked on this machine, the latest first.
const PICKS = "garam:errand-picks";
const picked = (): string[] => {
  try {
    const kept: unknown = JSON.parse(localStorage.getItem(PICKS) ?? "[]");
    return Array.isArray(kept) ? (kept as string[]) : [];
  } catch {
    return [];
  }
};
const keepPick = (bot: string) =>
  localStorage.setItem(
    PICKS,
    JSON.stringify(
      [bot, ...picked().filter((one) => one !== bot)].slice(0, 20),
    ),
  );

// What the person is told a refusal by; any other is told as a failure.
const REFUSALS = {
  "cowork.errand_bot_off": "errand.botOff",
  "cowork.errand_live": "errand.moved",
  "cowork.errand_over": "errand.moved",
  "cowork.task_moved": "errand.moved",
  "cowork.answered": "errand.moved",
  "cowork.errand_off": "assign.blocked",
  "cowork.errand_forbidden": "assign.blocked",
} as const;

const refusalKey = (error: unknown) => {
  const code = (error as { code?: string }).code ?? "";
  return REFUSALS[code as keyof typeof REFUSALS] ?? "errand.failed";
};

// An organization's task and the bot of the person's own that does it:
// the button that gives it or takes it back, drawn in the task's head,
// and under the task what stands of it, what the bot asks, and whose
// behalf it wrote on.
// Nothing is drawn where the server says nothing of errands.
export function TaskErrand({
  port,
  errand,
  mayGive,
  viewer,
  finished,
  written,
  own,
  face,
  t,
  newBot,
  changed,
  buttonAt,
  answerIn,
  openChat,
}: {
  port: ErrandPort;
  errand?: Errand;
  // Whether the caller may give the task, as `mayErrand` of the API
  // says it; absent where the server says nothing of errands.
  mayGive?: string;
  // The person looking, by the id the errand names them with.
  viewer?: string;
  // The task is done, which the server gives to no bot.
  finished?: boolean;
  written?: ErrandWriting;
  // Absent where the app runs no bot itself.
  own?: (name: string) => OwnBot | undefined;
  face: ErrandFaceOf;
  t: ErrandT;
  newBot: () => void;
  changed: () => void;
  // Where the button is drawn.
  buttonAt: HTMLElement | null;
  // Where the box for words to the bot stands; under its card when
  // absent.
  answerIn?: HTMLElement | null;
  // Opens a bot's own chat, by its ID on this machine.
  openChat?: (bot: string) => void;
}) {
  // Only the assignee gives a task, and only one that is not done.
  const may = !finished && !!mayGive && mayGive !== "not_assignee";
  const [held, setHeld] = useState<ErrandBot[]>();
  const [problem, setProblem] = useState<ReturnType<typeof refusalKey>>();
  const [unread, setUnread] = useState(false);
  const [busy, setBusy] = useState(false);
  // Set at once, so a second press before the next draw sends nothing.
  const sending = useRef(false);
  const { bots: listBots } = port;
  const read = useCallback(() => {
    listBots().then(
      (bots) => {
        setHeld(bots);
        setUnread(false);
      },
      () => setUnread(true),
    );
  }, [listBots]);
  // Why a bot's errand waits is told by its PC, so it is read again as
  // the errand moves.
  const at = errand && `${errand.id} ${errand.state}`;
  useEffect(() => {
    if (may) read();
  }, [may, read, at]);

  const given = held?.find((one) => one.id === errand?.bot.id);
  const looking =
    may &&
    ((errand?.state === "waiting" && !!given?.unable) ||
      !!given?.paused ||
      !!held?.some((one) => one.checking));
  useEffect(() => {
    if (!looking) return;
    const timer = setInterval(read, LOOK_EVERY);
    return () => clearInterval(timer);
  }, [looking, read]);

  const act = async (call: () => Promise<unknown>) => {
    if (sending.current) return false;
    sending.current = true;
    setBusy(true);
    setProblem(undefined);
    try {
      await call();
    } catch (error) {
      setProblem(refusalKey(error));
      return false;
    } finally {
      sending.current = false;
      setBusy(false);
      // Refused or not, the task may stand otherwise now.
      changed();
    }
    return true;
  };
  const pick = (bot: string) => {
    keepPick(bot);
    void act(() => port.assign(bot));
  };

  // Another's bot may have the id of one of this machine's, so a name is
  // looked up only for a bot of the person looking.
  // Until the person is known, the server's word on the question and on
  // who may give the task says whose it is.
  const theirs = viewer
    ? errand?.owner.id === viewer
    : !!errand?.question?.yours || may;
  const writerIsMine = !!viewer && written?.for.id === viewer;
  const here = (name: string, mine: boolean) =>
    mine ? own?.(name) : undefined;
  // The bots listed are the person's own.
  const botOf = (one: ErrandBot): AssignBot => {
    const mine = own?.(one.name);
    const engine = mine?.engine ?? ERRAND_ENGINE;
    return {
      id: one.id,
      name: mine?.name ?? one.name,
      face: mine?.id,
      // This machine's own bot is drawn as it has it now.
      look: mine ? undefined : one.look,
      line: mine?.role || one.pc || "",
      status:
        one.status === "working" ||
        one.status === "online" ||
        one.status === "offline"
          ? one.status
          : undefined,
      unavailable: one.off
        ? { why: "off" }
        : engine !== ERRAND_ENGINE
          ? { why: "engine", engine: ENGINES[engine] ?? engine }
          : one.unable
            ? { why: "pc", said: one.unable }
            : undefined,
    };
  };
  const last = picked();
  const rank = (id: string) => {
    const at = last.indexOf(id);
    return at < 0 ? last.length : at;
  };
  const bots = (held ?? []).map(botOf).sort((a, b) => rank(a.id) - rank(b.id));
  // The bot that has the task stands even where the list lacks it.
  let holder = bots.find((bot) => bot.id === errand?.bot.id);
  if (errand && !holder) {
    const mine = here(errand.bot.name, theirs);
    holder = {
      id: errand.bot.id,
      name: mine?.name ?? errand.bot.name,
      face: mine?.id,
      look: errand.bot.look,
    };
    bots.push(holder);
  }
  // It is drawn as it was when it was picked, wherever the task has it.
  if (holder && errand?.bot.look) holder.look = errand.bot.look;
  const blocked = mayGive !== "yes";
  const wrote = errand ? undefined : written;
  if (!may && !errand && !wrote) return null;
  const asked =
    errand?.state === "asking" && !errand.question?.answer
      ? errand.question
      : undefined;
  // The bot's own chat, where it runs on this machine.
  const chat = errand && here(errand.bot.name, theirs)?.id;
  const answer = (draft: ErrandAnswerDraft) =>
    act(() => port.answer(errand!.id, asked!.id, draft));
  const release = () => void act(() => port.release());
  // A paused bot is started first, and the task it had goes on.
  const paused = theirs && !!given?.paused && !!port.resume;
  const goOn = async () => {
    if (paused) await port.resume!(errand!.bot.name);
    if (errand!.state === "stopped")
      await port.restart(errand!.id, errand!.run!);
    read();
  };
  const endedRun =
    theirs && errand?.state === "stopped" ? errand.run : undefined;
  return (
    <>
      {may &&
        buttonAt &&
        createPortal(
          <AssignMenu
            // Where no more may be given, the bot that has it can still
            // be taken back.
            bots={
              blocked ? bots.filter((bot) => bot.id === errand?.bot.id) : bots
            }
            given={errand?.bot.id}
            blocked={blocked && !errand}
            busy={busy}
            list={unread ? "unread" : held ? undefined : "reading"}
            retry={read}
            className={inboxHeadAction}
            pick={pick}
            release={release}
            newBot={newBot}
            opened={read}
            face={face}
            t={t}
          />,
          buttonAt,
        )}
      {asked && holder && (
        <div className="mt-4 max-w-140 shrink-0">
          <ErrandQuestionCard
            // Under the name this machine knows the bot by.
            question={{ ...asked, by: { ...asked.by, name: holder.name } }}
            mine={theirs}
            status={holder.status}
            answer={(draft) => void answer(draft)}
            passage={
              theirs &&
              asked.kind === "copy" &&
              port.passage && (
                <Passage
                  key={asked.id}
                  bot={errand!.bot.id}
                  question={asked.id}
                  read={port.passage}
                />
              )
            }
            chat={chat && openChat ? () => openChat(chat) : undefined}
            busy={busy}
            face={(_, size, look) => face(holder.face ?? holder.id, size, look)}
            t={t}
          />
          {asked.yours && asked.kind !== "readers" && (
            <Words
              key={asked.id}
              question={asked.id}
              label={t("errand.answerTo", { name: holder.name })}
              sendLabel={t("errand.send")}
              place={answerIn}
              locked={busy}
              tooLong={t("errand.tooLong")}
              send={(text) => answer({ words: text })}
            />
          )}
        </div>
      )}
      {wrote && (
        <div className="mt-3 flex max-w-140 shrink-0 flex-col gap-3">
          {wrote.note && (
            <p className="rounded-card border border-edge px-5 py-4 text-sm leading-copy wrap-anywhere whitespace-pre-wrap text-foreground/90">
              {wrote.note}
            </p>
          )}
          <ErrandWrote
            bot={{
              ...wrote.by,
              name: here(wrote.by.name, writerIsMine)?.name ?? wrote.by.name,
            }}
            owner={wrote.for}
            at={wrote.at}
            face={(id, size, look) =>
              face(here(wrote.by.name, writerIsMine)?.id ?? id, size, look)
            }
            t={t}
          />
        </div>
      )}
      {errand && holder && !asked && (
        <div className="mt-3 shrink-0">
          <ErrandLine
            errand={{
              id: errand.id,
              bot: { ...errand.bot, name: holder.name },
              owner: errand.owner,
              state: errand.state,
            }}
            mine={theirs}
            status={holder.status}
            why={
              errand.state === "waiting" || paused
                ? theirs && whyUnavailable(holder, t)
                : endedRun === undefined
                  ? undefined
                  : endedRun === 0
                    ? t("errand.waitedOut")
                    : port.stopped && (
                        <Stopped
                          key={`${errand.id} ${endedRun}`}
                          errand={errand.id}
                          run={endedRun}
                          read={port.stopped}
                        />
                      )
            }
            restart={
              endedRun !== undefined || (errand.state === "waiting" && paused)
                ? () => void act(goOn)
                : undefined
            }
            paused={paused}
            signIn={theirs ? given?.signIn : undefined}
            busy={busy}
            // The face is this PC's bot's, where it is one.
            face={(_, size, look) => face(holder.face ?? holder.id, size, look)}
            t={t}
          />
        </div>
      )}
      {problem && (
        <p role="alert" className="mt-3 shrink-0 text-xs text-destructive">
          {t(problem)}
        </p>
      )}
    </>
  );
}

// The owner's own words the bot asks to copy, for the owner to see what
// they are asked about. Nothing is drawn where they cannot be read: the
// card says whose they are and how long.
function Passage({
  bot,
  question,
  read,
}: {
  bot: string;
  question: string;
  read: NonNullable<ErrandPort["passage"]>;
}) {
  const [text, setText] = useState<string>();
  // Read once: the app may give another function at each render.
  const reader = useRef(read);
  useEffect(() => {
    let gone = false;
    reader.current(bot, question).then(
      (words) => {
        if (!gone) setText(words);
      },
      () => {},
    );
    return () => {
      gone = true;
    };
  }, [bot, question]);
  return (
    text && (
      <blockquote className="max-h-40 overflow-y-auto rounded-lg bg-muted px-3 py-2 text-sm wrap-anywhere whitespace-pre-wrap">
        {text}
      </blockquote>
    )
  );
}

// Why a run ended, where this machine knows.
function Stopped({
  errand,
  run,
  read,
}: {
  errand: string;
  run: number;
  read: NonNullable<ErrandPort["stopped"]>;
}) {
  const [why, setWhy] = useState<string>();
  const reader = useRef(read);
  useEffect(() => {
    let gone = false;
    reader.current(errand, run).then(
      (said) => {
        if (!gone) setWhy(said);
      },
      () => {},
    );
    return () => {
      gone = true;
    };
  }, [errand, run]);
  return why;
}

// The box for the owner's own words to the bot.
function Words({
  question,
  label,
  sendLabel,
  place,
  locked,
  tooLong,
  send,
}: {
  question: string;
  label: string;
  sendLabel: string;
  place?: HTMLElement | null;
  // While something of the errand is being sent.
  locked: boolean;
  tooLong: string;
  send: (text: string) => Promise<boolean>;
}) {
  const { text, setText } = useUnsent(
    `errand/${question}`,
    useEnv().tasks?.port,
  );
  const box = (
    <Composer
      text={text}
      setText={setText}
      label={label}
      sendLabel={sendLabel}
      send={send}
      locked={locked}
      refuse={(written) =>
        lengthOf(written) > MAX_ANSWER ? tooLong : undefined
      }
      tall={!!place}
    />
  );
  return place ? createPortal(box, place) : <div className="mt-3">{box}</div>;
}
