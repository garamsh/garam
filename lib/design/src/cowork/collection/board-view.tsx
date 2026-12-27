import { useEffect, useMemo, useRef, useState } from "react";

import { cn } from "../../lib/class-names";
import { Face, useEnv, useName, useT } from "../env/env";
import { ScrollRow } from "../page/scroll-row";
import { optionTone, STATUS_DOT, ValueText } from "../props/value-text";
import { type Page, type PropDef, STATUSES } from "../port/model";
import type { ViewProps } from "./actions";
import { NewRow, Title } from "./rows";

// The properties a board can be grouped by, and its columns' keys.
const groupable = (d: PropDef) =>
  d.kind === "status" || d.kind === "select" || d.kind === "person";

function columnsOf(def: PropDef, people: string[]): string[] {
  if (def.kind === "status") return [...STATUSES];
  if (def.kind === "person") return [...people, ""];
  return [...(def.options ?? []).map((o) => o.id), ""];
}

export function BoardView({
  page,
  isDefault,
  children,
  actions,
  readOnly,
  fresh,
  done,
  create,
  drag,
  setDrag,
}: ViewProps) {
  const { t } = useT();
  const { people } = useEnv();
  const name = useName();
  const making = useRef(false);
  const group =
    page.sheet.find((d) => d.id === page.group && groupable(d)) ??
    page.sheet.find(groupable);

  // A board needs something to group by; the first board of a page
  // makes a status for it rather than asking, and one only looked at
  // offers to.
  const make = () => {
    if (group || readOnly || making.current) return;
    making.current = true;
    void Promise.resolve(actions.addProp(t("kind.status"), "status"))
      .then((made) => actions.setGroup(made.id))
      .finally(() => {
        making.current = false;
      });
  };
  const makeNow = useRef(make);
  useEffect(() => {
    makeNow.current = make;
  });
  useEffect(() => {
    if (isDefault) makeNow.current();
  }, [isDefault, group, readOnly]);

  const keys = useMemo(() => {
    if (!group) return [];
    const all = columnsOf(
      group,
      people.map((p) => p.id),
    );
    const ordered = (page.columns ?? []).filter((k) => all.includes(k));
    return [...ordered, ...all.filter((k) => !ordered.includes(k))];
  }, [group, page.columns, people]);
  const [over, setOver] = useState<{
    column: string;
    before: string | null;
  } | null>(null);
  const [colOver, setColOver] = useState<string | null>(null);
  if (!group)
    return readOnly || isDefault ? null : (
      <NewRow
        label={`${t("addProperty")}: ${t("kind.status")}`}
        onClick={make}
      />
    );

  const valueOf = (c: Page) => {
    const v = c.values[group.id];
    return v === undefined || v === null
      ? group.kind === "status"
        ? "planned"
        : ""
      : String(v);
  };
  const label = (key: string) => {
    if (group.kind === "status") return t(`status.${key}` as "status.done");
    if (group.kind === "person") return key ? name(key) : t("noValue");
    return group.options?.find((o) => o.id === key)?.name ?? t("noValue");
  };
  const dropCard = () => {
    if (drag?.kind === "card" && over) {
      actions.setValue(
        drag.id,
        group.id,
        over.column === "" ? null : over.column,
      );
      actions.movePage(drag.id, over.before);
    }
    if (drag?.kind === "column" && colOver && drag.id !== colOver) {
      const next = keys.filter((k) => k !== drag.id);
      next.splice(next.indexOf(colOver), 0, drag.id);
      actions.setColumns(next);
    }
    setOver(null);
    setColOver(null);
    setDrag(null);
  };

  return (
    <ScrollRow className="-mx-1 flex gap-3 pb-3">
      {keys.map((key) => {
        const cards = children.filter((c) => valueOf(c) === key);
        if (!cards.length && key === "") return null;
        return (
          <div
            key={key || "none"}
            onDragOver={(e) => {
              if (drag?.kind === "column") {
                e.preventDefault();
                setColOver(key);
              } else if (drag?.kind === "card") {
                e.preventDefault();
                if (over?.column !== key || over.before !== null)
                  if (!(e.target as HTMLElement).closest("[data-card]"))
                    setOver({ column: key, before: null });
              }
            }}
            onDrop={dropCard}
            className={cn(
              "group/item flex min-w-[10.5rem] flex-1 basis-0 flex-col gap-1.5 rounded-lg p-1.5 transition-colors",
              over?.column === key && drag?.kind === "card" && "bg-muted/50",
              colOver === key && "shadow-[-2px_0_0_0_var(--color-primary)]",
              drag?.id === key && "opacity-40",
            )}
          >
            <div
              draggable={!readOnly}
              onDragStart={() => setDrag({ kind: "column", id: key })}
              className="flex min-h-7 cursor-grab items-center gap-2 px-1 text-sm active:cursor-grabbing"
            >
              {group.kind === "status" && (
                <span className={cn("size-2 rounded-full", STATUS_DOT[key])} />
              )}
              {group.kind === "person" && key && <Face id={key} size={16} />}
              {group.kind === "select" && key ? (
                <span
                  className={cn("rounded px-1.5 py-px", optionTone(group, key))}
                >
                  {label(key)}
                </span>
              ) : (
                <span className="font-medium">{label(key)}</span>
              )}
              {/* Of a list read in part, only the cards read are counted. */}
              <span className="text-muted-foreground">
                {actions.showMore ? `${cards.length}+` : cards.length}
              </span>
            </div>
            {cards.map((c) => (
              <div
                key={c.id}
                data-card
                draggable={!readOnly && c.id !== fresh}
                onDragStart={() => setDrag({ kind: "card", id: c.id })}
                onDragOver={(e) => {
                  if (drag?.kind !== "card") return;
                  e.preventDefault();
                  const box = e.currentTarget.getBoundingClientRect();
                  const after = e.clientY > box.top + box.height / 2;
                  const at = cards.indexOf(c);
                  const before = after ? (cards[at + 1]?.id ?? null) : c.id;
                  if (over?.column !== key || over.before !== before)
                    setOver({ column: key, before });
                }}
                className={cn(
                  "flex cursor-grab flex-col gap-1.5 rounded-lg bg-card px-3 py-2 shadow-[0_0_0_1px_var(--color-border)] transition-shadow hover:shadow-[0_1px_3px_0_rgb(0_0_0/0.08),0_0_0_1px_var(--color-border)] active:cursor-grabbing",
                  drag?.id === c.id && "opacity-40",
                  over?.column === key &&
                    over.before === c.id &&
                    "shadow-[0_-2px_0_0_var(--color-primary),0_0_0_1px_var(--color-border)]",
                )}
              >
                <Title
                  actions={actions}
                  item={c}
                  editing={c.id === fresh}
                  done={done}
                  className="min-h-6 text-sm font-medium touch:min-h-11"
                />
                <CardMeta page={page} item={c} skip={group.id} />
              </div>
            ))}
            {!readOnly && (
              <NewRow
                onClick={() => create(key === "" ? {} : { [group.id]: key })}
              />
            )}
          </div>
        );
      })}
    </ScrollRow>
  );
}

// The faint line under a card's title: the values worth a glance.
function CardMeta({
  page,
  item,
  skip,
}: {
  page: Page;
  item: Page;
  skip: string;
}) {
  const shown = page.sheet.filter(
    (d) =>
      d.id !== skip && item.values[d.id] !== undefined && d.kind !== "text",
  );
  if (!shown.length) return null;
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
      {shown.map((d) => (
        <ValueText key={d.id} def={d} value={item.values[d.id]} />
      ))}
    </div>
  );
}
