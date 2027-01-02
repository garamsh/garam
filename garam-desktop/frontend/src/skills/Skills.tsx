import { useHeld } from "@garam/design/hooks/use-held";
import { SkillsProvider } from "@garam/design/skills/env";
import { type LibraryAt, SkillLibrary } from "@garam/design/skills/library";
import { type ReactNode, useMemo, useState } from "react";
import { SkillPage } from "@garam/design/skills/skill";

import { useLanguage } from "../i18n";
import { libraryPort } from "./libraryPort";
import type { SkillCalls } from "../core/skillAdmin";
import type { LibraryCalls } from "../core/skillLibrary";
import { skillsPort, useSkillsEnv } from "./skillsPort";

// The "Skills" screen of the person's own space, the one the web draws
// too. Where the person was is kept while another screen shows.
export function Skills({
  library,
  skills,
  account,
  head,
  openPage,
}: {
  library: LibraryCalls;
  skills?: SkillCalls;
  account?: string;
  // The frame's head, under which every skill is one screen.
  head?: (action: ReactNode) => ReactNode;
  // Opens a skill's page in Cowork.
  openPage?: (org: string, skill: string) => void;
}) {
  const env = useSkillsEnv();
  const { spoken } = useLanguage();
  const port = useMemo(
    () => libraryPort(library, spoken, account, skills),
    [library, spoken, account, skills],
  );
  const [at, go] = useHeld<LibraryAt>(
    { org: "", screen: "skills" },
    { tab: "browse" },
  );
  const admin = useMemo(
    () => (skills && account ? skillsPort(skills, account) : undefined),
    [skills, account],
  );
  const [org, setOrg] = useState<{ org: string; skill: string }>();
  return (
    <SkillsProvider env={env}>
      {head && org && admin ? (
        <div className="flex min-h-0 flex-1 flex-col overflow-y-auto px-4 pt-7 pb-16 md:px-10">
          <SkillPage
            key={org.skill}
            port={admin}
            org={org.org}
            id={org.skill}
            back={() => setOrg(undefined)}
            openPage={(skill) => openPage?.(org.org, skill)}
          />
        </div>
      ) : (
        <SkillLibrary
          port={port}
          at={at}
          go={go}
          head={head}
          openOrg={(org, skill) => setOrg({ org, skill })}
        />
      )}
    </SkillsProvider>
  );
}
