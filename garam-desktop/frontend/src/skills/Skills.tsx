import { useHeld } from "@garam/design/hooks/use-held";
import { SkillsProvider } from "@garam/design/skills/env";
import { type LibraryAt, SkillLibrary } from "@garam/design/skills/library";
import { useMemo } from "react";

import { useLanguage } from "../i18n";
import { libraryPort } from "./libraryPort";
import type { SkillCalls } from "../core/skillAdmin";
import type { LibraryCalls } from "../core/skillLibrary";
import { useSkillsEnv } from "./skillsPort";

// The "Skills" screen of the person's own space, the one the web draws
// too. Where the person was is kept while another screen shows.
export function Skills({
  library,
  skills,
  account,
}: {
  library: LibraryCalls;
  skills?: SkillCalls;
  account?: string;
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
  return (
    <SkillsProvider env={env}>
      <SkillLibrary port={port} at={at} go={go} />
    </SkillsProvider>
  );
}
