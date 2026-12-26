import { PlugIcon } from "lucide-react";
import { useId } from "react";

import { Button } from "../../ui/button";
import { factOf, type PartProps } from "./port";
import { cardBox, cardButton, CardRow, CardTile, TargetButton } from "./row";

export function ConnectorPart({ card, port, busy, press }: PartProps) {
  const id = useId();
  const name = factOf(card, "name");
  if (!name) return null;
  const offered = (pick: string) =>
    card.choices.some((choice) => choice.const === pick);
  return (
    <ul className={cardBox}>
      <CardRow
        mark={
          <CardTile>
            <PlugIcon />
          </CardTile>
        }
        name={name}
        nameId={`${id}name`}
        summary={factOf(card, "source")}
        button={
          <span className="flex shrink-0 flex-wrap justify-end gap-2">
            {offered("reject_once") && (
              <Button
                type="button"
                variant="ghost"
                className={cardButton}
                disabled={busy}
                onClick={() =>
                  press({ action: "accept", pick: "reject_once" })
                }
              >
                {port.say("card.notGive")}
              </Button>
            )}
            {offered("allow_always") && (
              <TargetButton
                id={`${id}give`}
                target={`${id}name`}
                label={port.say("card.give")}
                disabled={busy}
                press={() => press({ action: "accept", pick: "allow_always" })}
              />
            )}
          </span>
        }
      />
    </ul>
  );
}
