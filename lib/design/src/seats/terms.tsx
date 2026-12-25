import { lineDiff } from "../lib/line-diff";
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
      {terms.instructions !== undefined && (
        <div className="flex flex-col gap-1">
          <dt className="text-xs text-muted-foreground">
            {t("seat.instructions")}
          </dt>
          <dd className="rounded-xl border bg-card px-4 py-3 text-sm leading-read whitespace-pre-wrap wrap-anywhere">
            {terms.instructions}
          </dd>
        </div>
      )}
    </dl>
  );
}

// Terms that changed, each part shown once and whole: the lines added
// and taken out are marked, in words for who cannot see the marks.
export function TermsChange({
  before,
  after,
}: {
  before: SeatTerms;
  after: SeatTerms;
}) {
  const t = useT();
  const parts = [
    ["seat.draft.name", before.name, after.name, before.name !== after.name],
    ["seat.job", before.job, after.job, !!(before.job || after.job)],
    [
      "seat.instructions",
      before.instructions ?? "",
      after.instructions ?? "",
      !!(before.instructions ?? after.instructions),
    ],
  ] as const;
  return (
    <dl className="flex flex-col gap-3">
      {parts.map(
        ([word, from, to, shown]) =>
          shown && (
            <div key={word} className="flex flex-col gap-1">
              <dt className="text-xs text-muted-foreground">{t(word)}</dt>
              <dd className="rounded-xl border bg-card py-3 text-sm leading-read whitespace-pre-wrap wrap-anywhere">
                {lineDiff(from, to).map(({ mark, line }, at) => (
                  <div
                    key={at}
                    data-mark={mark}
                    className={`flex gap-2 px-4 ${mark === "+" ? "bg-foreground/10" : mark === "-" ? "text-muted-foreground" : ""}`}
                  >
                    <span aria-hidden className="w-2 shrink-0 select-none">
                      {mark}
                    </span>
                    <span className="min-w-0">
                      {mark !== " " && (
                        <span className="sr-only">
                          {t(
                            mark === "+"
                              ? "seat.change.added"
                              : "seat.change.removed",
                          )}{" "}
                        </span>
                      )}
                      {line}
                    </span>
                  </div>
                ))}
              </dd>
            </div>
          ),
      )}
    </dl>
  );
}
