"use client";

import { Star } from "lucide-react";

import { Button } from "@garam/design/ui/button";

import { useStarred } from "./starred";

/** Stars a bot into the sidebar's Starred group, or takes it out. */
export function StarButton({
  org,
  id,
  name,
}: {
  org: string;
  id: string;
  name: string;
}) {
  const { starred, toggle } = useStarred(org);
  const on = starred.some((bot) => bot.id === id);
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      aria-pressed={on}
      aria-label={`Star ${name}`}
      onClick={() => toggle({ id, name })}
    >
      <Star aria-hidden className={on ? "fill-current" : undefined} />
    </Button>
  );
}
