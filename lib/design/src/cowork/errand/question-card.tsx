import type { ReactNode } from "react";

import { cn } from "../../lib/class-names";
import { Button } from "../../ui/button";
import type { ButtonKind } from "../port/model";
import { ErrandFace, type ErrandFaceOf } from "./face";
import { particles } from "./josa";
import type {
  ErrandAnswerDraft,
  ErrandBotStatus,
  ErrandPress,
  ErrandQuestion,
  ErrandReader,
} from "./model";
import type { ErrandT } from "./words";

const TONE: Record<ButtonKind, string> = {
  primary:
    "border-transparent dark:border-transparent bg-foreground text-background hover:bg-foreground/85 hover:text-background dark:bg-foreground dark:hover:bg-foreground/85",
  default: "",
  danger: "text-destructive hover:text-destructive",
};

const readerName = (reader: ErrandReader, t: ErrandT) => {
  if (reader.kind === "organization") return t("errand.read.organization");
  if (reader.kind === "link") return t("errand.read.link");
  return reader.name || t("errand.read.unnamed");
};

// What an errand's bot asked its owner, or handed back to them. garam's
// own buttons (let it read, start over) stand apart from the answers
// the bot offers. Which pages, readers and skill are asked about is
// told to the owner alone; another reader is told the owner was asked.
// Every word of the bot's is drawn as text. Other words than a button
// are sent from the app's box (`window/composer`). A kind this does not
// know draws its words and no button.
export function ErrandQuestionCard({
  question,
  mine,
  status,
  answer,
  passage,
  chat,
  busy,
  face,
  t,
}: {
  question: ErrandQuestion;
  // Whether the reader is the errand's owner.
  mine: boolean;
  status?: ErrandBotStatus;
  answer: (draft: ErrandAnswerDraft) => void;
  // The owner's own words it would copy, where this machine keeps them.
  passage?: ReactNode;
  // Opens the chat with the bot in the person's own space; absent on a
  // screen that cannot, which says to go on at the PC.
  chat?: () => void;
  busy?: boolean;
  face: ErrandFaceOf;
  t: ErrandT;
}) {
  const { kind, handedBack, answer: given, by } = question;
  const handed = kind === "handed_back";
  const hidden =
    !mine && (kind === "read" || kind === "readers" || kind === "copy");
  const open = mine && question.yours && !given;
  const unnamed =
    !hidden &&
    (kind === "read" || kind === "readers") &&
    (question.pages?.length ?? 0) > 0 &&
    !question.readers;
  const may = (press: ErrandPress) => question.presses?.includes(press) ?? true;
  // A server that does not say what may be pressed is judged by the
  // pages: one the owner may not read, or that is not there, is not let.
  const lettable =
    !unnamed &&
    (question.presses
      ? may("let")
      : !question.pages?.some((page) => page.unreadable));

  const title = hidden
    ? t("errand.askedOwner")
    : handed
      ? handedBack?.left
      : kind === "readers"
        ? t("errand.readers.title")
        : kind === "copy"
          ? question.skill
            ? t("errand.copy.skill", { skill: question.skill })
            : t("errand.copy.instructions")
          : question.text;

  const press = (
    label: ReactNode,
    draft: ErrandAnswerDraft,
    tone: string,
    key?: string,
  ) => (
    <Button
      key={key}
      variant="outline"
      size="lg"
      disabled={busy}
      onClick={() => answer(draft)}
      className={cn(
        "h-auto min-h-10 rounded-row bg-transparent px-4 py-2 font-choice whitespace-normal touch:min-h-11 dark:bg-transparent",
        tone,
      )}
    >
      {label}
    </Button>
  );

  return (
    <div className="flex min-w-0 flex-col gap-3 rounded-xl border p-5">
      <p className="flex items-start gap-2 text-lead leading-6 font-title">
        <ErrandFace
          id={by.id}
          look={by.look}
          size={24}
          status={status}
          face={face}
          t={t}
        />
        <span className="min-w-0 wrap-anywhere whitespace-pre-wrap">
          {title}
        </span>
      </p>
      {handed && handedBack && (
        <p className="wrap-anywhere whitespace-pre-wrap">
          {[handedBack.done, handedBack.why].filter(Boolean).join(" ")}
        </p>
      )}
      {!hidden && (question.pages?.length ?? 0) > 0 && (
        <ul className="flex flex-col gap-1">
          {question.pages!.map((page) => (
            <li key={page.id} className="font-medium wrap-anywhere">
              {page.unreadable
                ? t("errand.read.page")
                : page.title || t("errand.read.untitled")}
            </li>
          ))}
        </ul>
      )}
      {!hidden && (question.readers?.length ?? 0) > 0 && (
        <p className="text-sm text-muted-foreground wrap-anywhere">
          {t("errand.read.readers", {
            names: question.readers!.map((r) => readerName(r, t)).join(", "),
          })}
        </p>
      )}
      {unnamed && (
        <p className="text-sm text-muted-foreground">
          {t("errand.read.tooMany")}
        </p>
      )}
      {!hidden && kind === "copy" && question.length && (
        <p className="text-sm text-muted-foreground">
          {t("errand.copy.length", { count: question.length })}
        </p>
      )}
      {!hidden && kind === "copy" && passage}
      {given ? (
        <p role="status" className="rounded-lg bg-muted px-3 py-2 font-medium">
          {given.press === "let"
            ? t("errand.answered.let")
            : given.press === "start_over"
              ? t("errand.answered.startOver")
              : (given.label ?? given.words)}
        </p>
      ) : (
        open && (
          <div className="flex flex-wrap gap-2 empty:hidden">
            {kind === "question" &&
              question.buttons?.map((b, i) =>
                press(b.label, { button: i }, TONE[b.kind], b.label),
              )}
            {kind === "read" &&
              lettable &&
              press(t("errand.read.let"), { press: "let" }, TONE.primary)}
            {kind === "readers" && (
              <>
                {lettable &&
                  press(
                    t("errand.readers.let"),
                    { press: "let" },
                    TONE.primary,
                  )}
                {may("start_over") &&
                  press(
                    t("errand.readers.startOver"),
                    { press: "start_over" },
                    TONE.default,
                  )}
              </>
            )}
            {kind === "copy" &&
              may("let") &&
              press(t("errand.copy.let"), { press: "let" }, TONE.primary)}
          </div>
        )
      )}
      {handed &&
        mine &&
        (chat ? (
          <Button
            size="lg"
            onClick={chat}
            className={cn("self-start touch:min-h-11", TONE.primary)}
          >
            {t("errand.handedBack.chat", {
              bot: by.name,
              wa: particles(by.name).wa,
            })}
          </Button>
        ) : (
          <p className="text-sm text-muted-foreground">
            {t("errand.handedBack.onPc", { bot: by.name })}
          </p>
        ))}
    </div>
  );
}
