import type { ComponentProps } from "react";

import { Skills } from "../skills/Skills";
import type { Head } from "./Head";

// The Teams menu's "Skills" tab: the skills under the frame's head.
export function TeamSkills({
  head,
  ...skills
}: {
  head: Head;
  openPage: (org: string, skill: string) => void;
} & Omit<ComponentProps<typeof Skills>, "head" | "openPage">) {
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <Skills {...skills} head={head} />
    </div>
  );
}
