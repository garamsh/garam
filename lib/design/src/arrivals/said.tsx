import { Face } from "./face";
import type { Sender } from "./model";

// One thing somebody said: who, when and the words.
export function Said({
  from,
  time,
  text,
}: {
  from?: Sender;
  time: string;
  text: string;
}) {
  return (
    <div className="grid grid-cols-[1.5rem_minmax(0,1fr)] gap-x-3 py-2 text-sm leading-6">
      {from && <Face sender={from} size={24} />}
      <p className="col-start-2 row-start-1 flex leading-6 font-title">
        <span className="min-w-0 truncate">{from?.name}</span>
        <time className="ml-auto pl-2 text-xs font-normal text-muted-foreground">
          {time}
        </time>
      </p>
      <p className="col-start-2 leading-6 whitespace-pre-wrap wrap-anywhere">
        <Mentions text={text} />
      </p>
    </div>
  );
}

// A mention stands out in what was said.
export function Mentions({ text }: { text: string }) {
  return text.split(/(@[^\s,.]+)/).map((part, place) =>
    place % 2 ? (
      <span key={place} className="font-choice text-brand">
        {part}
      </span>
    ) : (
      part
    ),
  );
}
