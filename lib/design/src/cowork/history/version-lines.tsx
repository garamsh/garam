import { cn } from "../../lib/class-names";
import { plain } from "../editor/blocks";
import { useT } from "../env/env";
import type { Version } from "../port/model";

// A version's lines against the one before it: what it added, what it
// changed and, struck through, what it took out.
export function VersionLines({
  now,
  before,
}: {
  now: Version;
  before?: Version;
}) {
  const { t } = useT();
  const was = new Map((before?.blocks ?? []).map((b) => [b.id, b.text]));
  const kept = new Set(now.blocks.map((b) => b.id));
  const lines: {
    id: string;
    text: string;
    how: "same" | "new" | "changed" | "gone";
  }[] = [];
  now.blocks.forEach((b) => {
    if (!before) lines.push({ id: b.id, text: b.text, how: "same" });
    else if (!was.has(b.id)) lines.push({ id: b.id, text: b.text, how: "new" });
    else
      lines.push({
        id: b.id,
        text: b.text,
        how: was.get(b.id) === b.text ? "same" : "changed",
      });
  });
  for (const b of before?.blocks ?? [])
    if (!kept.has(b.id)) lines.push({ id: b.id, text: b.text, how: "gone" });
  return (
    <ul className="flex flex-col gap-0.5">
      {lines
        .filter((l) => plain(l.text))
        .map((l) => (
          <li
            key={`${l.how}-${l.id}`}
            className={cn(
              "rounded px-1",
              l.how === "new" && "bg-emerald-500/15",
              l.how === "changed" && "bg-amber-500/15",
              l.how === "gone" &&
                "bg-red-500/10 text-muted-foreground line-through",
            )}
          >
            {l.how !== "same" && (
              <span className="sr-only">{t(`history.${l.how}`)}: </span>
            )}
            {plain(l.text)}
          </li>
        ))}
    </ul>
  );
}
