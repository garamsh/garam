import { useId } from "react";

import { factOf, type PartProps } from "./port";
import { cardBox, CardRow, CardTile, TargetButton } from "./row";

export function ContactPart({ card, port, busy, press }: PartProps) {
  const id = useId();
  return (
    <ul className={cardBox}>
      {card.choices.map((choice) => {
        // A contact garam did not name cannot be chosen.
        const name = factOf(card, "name", choice.const);
        if (!name) return null;
        const of = `${id}${choice.const}`;
        return (
          <CardRow
            key={choice.const}
            mark={
              port.face?.(card, choice.const) ?? (
                <CardTile>{[...name][0]}</CardTile>
              )
            }
            name={name}
            nameId={`${of}name`}
            summary={factOf(card, "affiliation", choice.const)}
            button={
              <TargetButton
                id={of}
                target={`${of}name`}
                label={port.say("card.pick")}
                disabled={busy}
                press={() => press({ action: "accept", pick: choice.const })}
              />
            }
          />
        );
      })}
    </ul>
  );
}
