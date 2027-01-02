import { CheckIcon, ChevronRightIcon, LoaderCircleIcon } from "lucide-react";
import { useId, useState } from "react";

import { cn } from "../../lib/class-names";
import type { CardChoice, PartProps } from "./port";

// One choice's face, which is the whole button.
const face =
  "flex w-full min-w-0 cursor-pointer items-center gap-3.5 rounded-[17px] py-3.5 pr-4 pl-4.25 text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50 disabled:cursor-default";
const plain = "bg-ask-choice enabled:hover:bg-ask-choice-hover";
const picked = "bg-ask-picked enabled:hover:bg-ask-picked-hover";

export function ChoosePart({ card, port, busy, press }: PartProps) {
  return (
    <Choices
      choices={card.choices}
      multiple={card.multiple}
      words={{
        recommended: port.say("card.recommended"),
        answer: port.say("card.answer"),
        answerWith: (count) => port.say("card.answerWith", { count }),
      }}
      busy={busy}
      press={(picks) =>
        press(
          card.multiple
            ? { action: "accept", picks }
            : { action: "accept", pick: picks[0] },
        )
      }
    />
  );
}

// A choice as it is drawn; `danger` is one of a task that undoes
// something.
export type Choice = CardChoice & { danger?: boolean };

export interface ChoiceWords {
  // Read into the name of a choice the bot suggests.
  recommended: string;
  // The button of a question that takes several, with nothing ticked
  // and with so many.
  answer: string;
  answerWith: (count: number) => string;
}

/**
 * A question's choices, one over another. A press of one answers, and of
 * a question that takes several the button under them does, with what is
 * ticked; what the bot suggests starts ticked.
 */
export function Choices({
  choices,
  multiple = false,
  words,
  busy,
  press,
}: {
  choices: readonly Choice[];
  multiple?: boolean;
  words: ChoiceWords;
  busy: boolean;
  press: (picks: string[]) => void;
}) {
  const id = useId();
  const [ticked, setTicked] = useState<ReadonlySet<string>>(
    () =>
      new Set(
        multiple
          ? choices.filter((one) => one.recommended).map((one) => one.const)
          : [],
      ),
  );
  // The choice whose answer is on its way.
  const [pressed, setPressed] = useState<string>();
  const count = ticked.size;
  return (
    <>
      <ul className="mt-5 flex w-full flex-col gap-2">
        {choices.map((choice) => {
          const on = multiple ? ticked.has(choice.const) : !!choice.recommended;
          return (
            <li key={choice.const} className="flex min-w-0">
              <button
                type="button"
                role={multiple ? "checkbox" : undefined}
                aria-checked={multiple ? on : undefined}
                aria-labelledby={`${
                  choice.recommended ? `${id}r ` : ""
                }${id}t${choice.const}`}
                aria-describedby={
                  choice.note ? `${id}n${choice.const}` : undefined
                }
                className={cn(face, on ? picked : plain)}
                disabled={busy}
                onClick={() => {
                  if (!multiple) {
                    setPressed(choice.const);
                    press([choice.const]);
                    return;
                  }
                  setTicked((was) => {
                    const next = new Set(was);
                    if (!next.delete(choice.const)) next.add(choice.const);
                    return next;
                  });
                }}
              >
                <span className="min-w-0 flex-1">
                  <bdi
                    id={`${id}t${choice.const}`}
                    className={cn(
                      "block text-lead leading-[1.4] font-[650] tracking-tight wrap-anywhere",
                      on && "text-ask-picked-name",
                      choice.danger && "text-danger",
                    )}
                  >
                    {choice.title}
                  </bdi>
                  {choice.note && (
                    <bdi
                      id={`${id}n${choice.const}`}
                      className="mt-px block text-sm leading-normal wrap-anywhere text-ask-note"
                    >
                      {choice.note}
                    </bdi>
                  )}
                </span>
                {multiple ? (
                  <span
                    aria-hidden
                    className={cn(
                      "grid size-5.5 shrink-0 place-items-center rounded-[7px]",
                      on
                        ? "bg-ask-picked-mark text-ask-card"
                        : "ring-[1.6px] ring-ask-box ring-inset",
                    )}
                  >
                    {on && <CheckIcon className="size-4" />}
                  </span>
                ) : busy && pressed === choice.const ? (
                  <LoaderCircleIcon
                    aria-hidden
                    className="size-4.75 shrink-0 animate-spin text-ask-mark"
                  />
                ) : (
                  <ChevronRightIcon
                    aria-hidden
                    className={cn(
                      "size-4.75 shrink-0",
                      on ? "text-ask-picked-mark" : "text-ask-mark",
                    )}
                  />
                )}
              </button>
            </li>
          );
        })}
      </ul>
      {/* Read into the name of the choice it is said of. */}
      <span id={`${id}r`} hidden>
        {words.recommended}
      </span>
      {multiple && (
        <button
          type="button"
          className="mt-3 flex min-h-12.5 w-full cursor-pointer items-center justify-center rounded-[17px] bg-ask-go px-4 py-2 text-center text-lead leading-[1.3] font-semibold text-ask-go-text outline-none focus-visible:ring-3 focus-visible:ring-ring/50 disabled:cursor-default disabled:opacity-40"
          disabled={busy || count === 0}
          onClick={() =>
            press(
              choices
                .filter((one) => ticked.has(one.const))
                .map((one) => one.const),
            )
          }
        >
          {count > 0 ? words.answerWith(count) : words.answer}
        </button>
      )}
    </>
  );
}
