import { Button } from "@garam/design/ui/button";
import { StarIcon } from "lucide-react";

import { type Star, useStars } from "./stars";

// The star toggle on a chat's, a document's or a bot's header.
export function StarButton(star: Star) {
  const stars = useStars();
  const on = stars.starred(star.kind, star.id);
  return (
    <Button
      variant="ghost"
      size="icon"
      aria-label="Star"
      aria-pressed={on}
      onClick={() => stars.toggle(star)}
    >
      <StarIcon aria-hidden className={on ? "fill-current text-primary" : ""} />
    </Button>
  );
}
