import { Button } from "../../ui/button";
import { Textarea } from "../../ui/textarea";

// What the person was writing where there is nothing left to send it to:
// an answer to a question that was settled, a reply in a conversation
// that was deleted. It is still theirs, to read, copy or throw away.
export function LeftWords({
  text,
  label,
  copy,
  discard,
  drop,
}: {
  text: string;
  label: string;
  // The words of the two buttons.
  copy: string;
  discard: string;
  drop: () => void;
}) {
  if (!text.trim()) return null;
  return (
    <div className="flex flex-col gap-2">
      <Textarea
        readOnly
        rows={1}
        value={text}
        aria-label={label}
        className="min-h-9 resize-none"
      />
      <div className="flex items-center justify-end gap-2">
        <span className="flex-1 text-xs text-muted-foreground">{label}</span>
        <Button variant="ghost" size="sm" onClick={drop} className="touch:h-11">
          {discard}
        </Button>
        <Button
          variant="outline"
          size="sm"
          onClick={() => void navigator.clipboard.writeText(text)}
          className="touch:h-11"
        >
          {copy}
        </Button>
      </div>
    </div>
  );
}
