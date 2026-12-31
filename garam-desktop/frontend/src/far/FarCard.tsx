import { Button } from "@garam/design/ui/button";
import { CheckIcon } from "lucide-react";

import type * as app from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { useT } from "../i18n";
import { Named } from "./Named";

// What a bot of another PC asks, in that PC's words. Pressed says that a
// press from here is on its way.
export function FarCard({
  card,
  name,
  pressed,
  press,
}: {
  card: app.RemoteFarCard;
  // The other PC's name.
  name: string;
  pressed: boolean;
  press: (pick: string) => void;
}) {
  const t = useT();
  const chosen = (card.Buttons ?? []).find((one) => one.Const === card.Pick);
  return (
    <section className="mt-3 flex w-full min-w-0 flex-col items-start gap-2 rounded-xl border p-3 break-keep">
      {card.Title && <p className="text-sm font-semibold">{card.Title}</p>}
      <p
        dir="auto"
        className="max-w-full text-read leading-chat wrap-anywhere whitespace-pre-wrap [unicode-bidi:isolate]"
      >
        {card.Text}
      </p>
      {(card.Facts?.length ?? 0) > 0 && (
        <dl className="grid max-w-full grid-cols-[auto_1fr] gap-x-3 text-sm">
          {card.Facts?.map((fact, at) => (
            <div key={at} className="contents">
              <dt className="text-muted-foreground">{fact.Name}</dt>
              <dd className="min-w-0 wrap-anywhere">{fact.Value}</dd>
            </div>
          ))}
        </dl>
      )}
      {!card.Open ? (
        <p className="flex items-center gap-2 text-sm text-muted-foreground">
          <CheckIcon aria-hidden className="size-4 shrink-0" />
          {chosen?.Title || card.Pick || t("far.answered")}
        </p>
      ) : !card.Here || !card.Buttons?.length ? (
        <p className="text-sm text-muted-foreground">
          <Named word="far.answerThere" name={name} />
        </p>
      ) : (
        <div className="flex flex-wrap gap-2">
          {card.Buttons.map((button) => (
            <Button
              key={button.Const}
              type="button"
              variant="outline"
              disabled={pressed}
              title={button.Note || undefined}
              onClick={() => press(button.Const)}
            >
              {button.Title || button.Const}
            </Button>
          ))}
        </div>
      )}
    </section>
  );
}

// A send that waits under a message: it is allowed on that PC alone, so
// the line says where and nothing of what would be sent.
export function SendWaits({ name }: { name: string }) {
  return (
    <p className="mt-3 w-full min-w-0 rounded-xl border p-3 text-sm break-keep text-muted-foreground">
      <Named word="far.allowThere" name={name} />
    </p>
  );
}
