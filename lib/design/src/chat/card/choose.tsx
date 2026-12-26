import { useId } from "react";

import { cn } from "../../lib/utils";
import { Button } from "../../ui/button";
import type { PartProps } from "./port";
import { cardBox } from "./row";

// The labels that still stand side by side, taken together.
const SIDE_BY_SIDE = 24;

export function ChoosePart({ card, busy, press }: PartProps) {
  const id = useId();
  const across =
    card.choices.every((choice) => !choice.note) &&
    card.choices.reduce((all, choice) => all + choice.title.length, 0) <=
      SIDE_BY_SIDE;
  return (
    <ul
      className={cn(
        cardBox,
        "flex gap-2 py-3",
        across ? "flex-row flex-wrap" : "flex-col items-stretch",
      )}
    >
      {card.choices.map((choice) => (
        <li key={choice.const} className="flex min-w-0 flex-col">
          <Button
            type="button"
            variant="outline"
            className="h-auto min-h-8.5 justify-start rounded-row px-3.25 py-1.5 text-left text-sm font-choice wrap-anywhere whitespace-normal max-md:min-h-10"
            aria-describedby={choice.note ? `${id}${choice.const}` : undefined}
            disabled={busy}
            onClick={() => press({ action: "accept", pick: choice.const })}
          >
            <bdi>{choice.title}</bdi>
          </Button>
          {choice.note && (
            <p
              id={`${id}${choice.const}`}
              className="px-3.25 pt-1 text-xs wrap-anywhere text-muted-foreground"
            >
              <bdi>{choice.note}</bdi>
            </p>
          )}
        </li>
      ))}
    </ul>
  );
}
