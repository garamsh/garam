import { Plus } from "lucide-react";
import { useId, useState } from "react";

import { cn } from "../../lib/class-names";
import { useT } from "../env/env";
import type { BlockType } from "../port/model";
import type { BuiltinTemplate } from "./builtin-templates";

// How many cards a row holds, and so how many of the app's own stand in
// sight.
const SHOWN = 4;

export interface TemplateCard {
  id: string;
  name: string;
  // Who reads it or what it is for, under the name.
  about?: string;
  // The kind of each of its lines, which its picture is drawn from.
  lines?: BlockType[];
  makes?: BuiltinTemplate["makes"];
  // Kept behind "see all".
  further?: boolean;
}

const BAR = "mb-2 block h-1.5 rounded-full bg-muted-foreground/35";
const BLOCK = "rounded bg-muted-foreground/20";
const WIDTHS = ["90%", "80%", "60%", "85%"];

// A template drawn small from what it holds; no picture is stored.
function Sketch({ lines = [], makes }: Pick<TemplateCard, "lines" | "makes">) {
  if (makes === "folder")
    return (
      <div className="grid grid-cols-3 gap-2">
        {Array.from({ length: 6 }, (_, i) => (
          <span key={i} className={`h-10 ${BLOCK}`} />
        ))}
      </div>
    );
  if (makes === "board")
    return (
      <div className="grid grid-cols-3 gap-2">
        {[3, 2, 1].map((cards) => (
          <div key={cards}>
            <span className={`${BAR} w-2/3`} />
            {Array.from({ length: cards }, (_, i) => (
              <span key={i} className={`mb-1.5 block h-4 ${BLOCK}`} />
            ))}
          </div>
        ))}
      </div>
    );
  if (makes === "table")
    return Array.from({ length: 5 }, (_, i) => (
      <div key={i} className="mb-2 flex items-center gap-2">
        <span className={`size-2 ${BLOCK}`} />
        <span
          className="h-1.5 rounded-full bg-muted-foreground/35"
          style={{ width: WIDTHS[i % WIDTHS.length] }}
        />
      </div>
    ));
  return lines.map((type, i) =>
    type.startsWith("h") ? (
      <span
        key={i}
        className="mb-3 block h-2 w-[45%] rounded-full bg-muted-foreground/70"
      />
    ) : (
      <span
        key={i}
        className={BAR}
        style={{ width: WIDTHS[i % WIDTHS.length] }}
      />
    ),
  );
}

function Card({
  card,
  apply,
}: {
  card: TemplateCard;
  apply: (id: string) => void;
}) {
  const id = useId();
  return (
    <li className="min-w-0">
      <button
        type="button"
        onClick={() => apply(card.id)}
        aria-labelledby={`${id}name`}
        aria-describedby={card.about ? `${id}about` : undefined}
        className="block h-full w-full overflow-hidden rounded-xl border bg-card text-left touch:min-h-11 hover:border-brand focus-visible:border-brand"
      >
        <span
          aria-hidden
          className="block h-32 overflow-hidden bg-muted/70 px-4 pt-4"
        >
          <Sketch lines={card.lines} makes={card.makes} />
        </span>
        <span
          id={`${id}name`}
          className={cn(
            "block truncate px-3 pt-3 text-sm font-medium",
            !card.about && "pb-3",
          )}
        >
          {card.name}
        </span>
        {card.about && (
          <span
            id={`${id}about`}
            className="block truncate px-3 pt-0.5 pb-3 text-xs leading-4.5 text-muted-foreground"
          >
            {card.about}
          </span>
        )}
      </button>
    </li>
  );
}

// An empty page's starting points, under the line where the writing
// would go; the first character typed takes them away.
export function Templates({
  own,
  builtins,
  apply,
  create,
  failed,
}: {
  // The app's own, which were made for this place.
  own: TemplateCard[];
  builtins: TemplateCard[];
  apply: (id: string) => void;
  // Absent where no template can be made here.
  create?: () => void;
  // Why the last one picked was not applied.
  failed?: string;
}) {
  const { t } = useT();
  const [all, setAll] = useState(false);
  if (!own.length && !builtins.length && !create) return null;
  // The card that makes one takes a place in the first row of one's own.
  const shownOwn = create ? SHOWN - 1 : SHOWN;
  const further =
    own.length > shownOwn || builtins.some((card) => card.further);
  const sections = [
    {
      title: t("ownTemplates"),
      cards: all ? own : own.slice(0, shownOwn),
      create,
    },
    {
      title: t("builtinTemplates"),
      cards: all ? builtins : builtins.filter((card) => !card.further),
    },
  ].filter((section) => section.cards.length || section.create);
  return (
    <div className="@container animate-in duration-150 fade-in-0">
      {failed && (
        <p role="alert" className="mt-4 text-xs text-danger">
          {t("templateFailed", { why: failed })}
        </p>
      )}
      {sections.map(({ title, cards, create }, first) => (
        <section key={title} aria-label={title}>
          <div className="mt-8 mb-3 flex items-center gap-2 text-xs text-muted-foreground">
            <h2 className="min-w-0 flex-1 truncate">{title}</h2>
            {first === 0 && further && !all && (
              <button
                type="button"
                onClick={() => setAll(true)}
                className="text-sm text-foreground hover:bg-muted touch:h-11"
              >
                {t("allTemplates")}
              </button>
            )}
          </div>
          <ul className="grid grid-cols-2 gap-4 @2xl:grid-cols-4">
            {cards.map((card) => (
              <Card key={card.id} card={card} apply={apply} />
            ))}
            {create && (
              <li className="min-w-0">
                <button
                  type="button"
                  onClick={create}
                  className="flex h-full min-h-32 w-full flex-col items-center justify-center gap-2 rounded-xl border border-dashed text-sm text-muted-foreground hover:border-brand hover:text-foreground focus-visible:border-brand"
                >
                  <Plus aria-hidden className="size-4" />
                  {t("newTemplate")}
                </button>
              </li>
            )}
          </ul>
        </section>
      ))}
    </div>
  );
}
