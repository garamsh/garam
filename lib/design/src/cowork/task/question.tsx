import { useEffect, useRef, useState } from "react";

import { Button } from "../../ui/button";
import { Textarea } from "../../ui/textarea";
import { cn } from "../../lib/utils";
import { ago, useEnv, useT } from "../env/env";
import type {
  AnswerDraft,
  Question,
  Task,
  TaskButton as Choice,
} from "../port/model";
import { QuestionSettled, type Refusal, refusalOf } from "../port/port";
import { Composer } from "../window/composer";
import { useUnsent } from "../window/unsent";
import { lengthOf, MAX_ANSWER } from "./draft";
import { useTaskEnv } from "./env";
import { usePartyName } from "./party";

// The longest label of a button that stands beside another.
const SHORT = 10;
const sideBySide = (buttons: Choice[]) =>
  buttons.length <= 2 &&
  buttons.every((b) => !b.note && lengthOf(b.label) <= SHORT);

const TONE: Record<Choice["kind"], string> = {
  primary:
    "border-transparent bg-foreground text-background hover:bg-foreground/85 hover:text-background dark:bg-foreground dark:hover:bg-foreground/85",
  default: "",
  danger: "text-destructive hover:text-destructive",
};

// A question of a task with the buttons its asker chose, drawn from its
// record wherever it stands: a task's window, its page, the Inbox and a
// chat. A button picks its answer and runs nothing, and the person may
// always answer in other words. Once it has an answer, whoever gave it,
// it shows that one. Everything in it is its writer's, drawn as text.
export function QuestionCard({
  page,
  question: given,
  changed,
}: {
  // The task's page.
  page: string;
  question: Question;
  // The task as an answer or a withdrawal left it; absent where the
  // question was found settled by someone else.
  changed?: (task?: Task) => void;
}) {
  const { t, port } = useTaskEnv();
  const { t: say } = useT();
  const { viewer } = useEnv();
  const name = usePartyName();
  const [settled, setSettled] = useState<Question>();
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useState<Refusal>();
  const {
    text: written,
    setText: setWritten,
    unkept,
    unread,
  } = useUnsent(`answer/${given.id}`, port);
  const end = useRef<HTMLParagraphElement>(null);

  // What was read since says more than what this part was told.
  const over = (q: Question) => !!q.answer || q.withdrawnAt !== undefined;
  const question = !over(given) && settled?.id === given.id ? settled : given;
  const { answer, buttons } = question;

  // The button pressed is gone, and the focus with it.
  useEffect(() => {
    const now = document.activeElement;
    if (settled && (!now || now === document.body)) end.current?.focus();
  }, [settled]);

  const send = async (work: () => Promise<Task>): Promise<boolean> => {
    if (sending) return false;
    setSending(true);
    setFailed(undefined);
    try {
      const task = await work();
      if (task.answered?.id === question.id) setSettled(task.answered);
      changed?.(task);
      return true;
    } catch (error) {
      if (error instanceof QuestionSettled) {
        setSettled(error.question);
        changed?.();
      } else setFailed(refusalOf(error));
      return false;
    } finally {
      setSending(false);
    }
  };
  const reply = (draft: AnswerDraft) =>
    send(() => port.answerQuestion(page, question.id, draft));

  return (
    <div className="flex flex-col gap-3">
      <p className="break-words whitespace-pre-wrap">{question.text}</p>
      {over(question) ? (
        <>
          <p
            ref={end}
            tabIndex={-1}
            role="status"
            className="flex flex-col gap-0.5 rounded-lg bg-muted px-3 py-2 outline-none"
          >
            {answer ? (
              <>
                <span className="font-medium break-words whitespace-pre-wrap">
                  {"label" in answer ? answer.label : answer.words}
                </span>
                <span className="text-xs text-muted-foreground">
                  {t("question.answered", {
                    who: name(answer.by),
                    when: ago(say, answer.at),
                  })}
                </span>
              </>
            ) : (
              <span className="text-muted-foreground">
                {t("question.withdrawn")}
              </span>
            )}
          </p>
          {/* What the person was writing when it ended is still theirs. */}
          {written.trim() && (
            <div className="flex flex-col gap-2">
              <Textarea
                readOnly
                rows={1}
                value={written}
                aria-label={t("question.unsent")}
                className="min-h-9 resize-none"
              />
              <div className="flex items-center justify-end gap-2">
                <span className="flex-1 text-xs text-muted-foreground">
                  {t("question.unsent")}
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setWritten("")}
                  className="touch:h-11"
                >
                  {t("task.discard")}
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => void navigator.clipboard.writeText(written)}
                  className="touch:h-11"
                >
                  {t("question.copy")}
                </Button>
              </div>
            </div>
          )}
        </>
      ) : (
        <>
          {buttons.length > 0 && (
            <div
              className={cn(
                "grid gap-2",
                sideBySide(buttons) && buttons.length === 2 && "grid-cols-2",
              )}
            >
              {buttons.map((b, i) => (
                <Button
                  key={b.label}
                  variant="outline"
                  size="lg"
                  disabled={!question.yours || sending}
                  onClick={() => void reply({ button: i })}
                  className={cn(
                    "h-auto min-h-9 flex-col gap-0 py-1.5 whitespace-normal touch:min-h-11",
                    TONE[b.kind],
                  )}
                >
                  <span className="max-w-full break-words">{b.label}</span>
                  {b.note && (
                    <span className="max-w-full text-xs font-normal break-words opacity-80">
                      {b.note}
                    </span>
                  )}
                </Button>
              ))}
            </div>
          )}
          {question.yours && (
            <Composer
              text={written}
              setText={setWritten}
              label={t("question.otherwise")}
              sendLabel={t("question.send")}
              refuse={(text) =>
                lengthOf(text) > MAX_ANSWER ? t("question.tooLong") : undefined
              }
              send={(words) => reply({ words })}
            />
          )}
          {question.by.id === viewer && (
            <Button
              variant="ghost"
              size="sm"
              disabled={sending}
              onClick={() =>
                void send(async () => {
                  const task = await port.withdrawQuestion(page, question.id);
                  setSettled({ ...question, withdrawnAt: Date.now() });
                  return task;
                })
              }
              className="self-start text-muted-foreground touch:h-11"
            >
              {t("question.withdraw")}
            </Button>
          )}
        </>
      )}
      {unread && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("question.unsentUnread")}
        </p>
      )}
      {unkept && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("task.unkept")}
        </p>
      )}
      {failed && (
        <p role="alert" className="text-xs text-destructive">
          {t(`task.failed.${failed}`)}
        </p>
      )}
    </div>
  );
}
