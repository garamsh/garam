import { useT } from "./env";
import type { SeatTerms } from "./model";

// A seat's terms, whole: what it is for and what its bot is told.
export function Terms({ terms }: { terms: SeatTerms }) {
  const t = useT();
  return (
    <dl className="flex flex-col gap-3">
      {terms.job && (
        <div className="flex flex-col gap-1">
          <dt className="text-xs text-muted-foreground">{t("seat.job")}</dt>
          <dd className="text-sm wrap-anywhere">{terms.job}</dd>
        </div>
      )}
      <div className="flex flex-col gap-1">
        <dt className="text-xs text-muted-foreground">
          {t("seat.instructions")}
        </dt>
        {terms.instructions === undefined ? (
          <dd className="text-sm text-muted-foreground">
            {t("seat.instructionsHidden")}
          </dd>
        ) : (
          <dd className="rounded-xl border bg-card px-4 py-3 text-sm leading-read whitespace-pre-wrap wrap-anywhere">
            {terms.instructions}
          </dd>
        )}
      </div>
    </dl>
  );
}

// Terms that changed: what the bot runs with, and what is asked for.
export function TermsChange({
  before,
  after,
}: {
  before: SeatTerms;
  after: SeatTerms;
}) {
  const t = useT();
  return (
    <div className="flex flex-col gap-5">
      {(
        [
          ["seat.change.before", before],
          ["seat.change.after", after],
        ] as const
      ).map(([word, terms]) => (
        <section
          key={word}
          aria-label={t(word)}
          className="flex flex-col gap-2"
        >
          <h2 className="text-sm font-semibold">{t(word)}</h2>
          {terms.name !==
            (word === "seat.change.before" ? after : before).name && (
            <p className="text-sm wrap-anywhere">{terms.name}</p>
          )}
          <Terms terms={terms} />
        </section>
      ))}
    </div>
  );
}
