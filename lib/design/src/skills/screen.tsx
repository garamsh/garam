import type { SkillsPort } from "./port";
import { SkillList } from "./list";
import { SkillPage } from "./skill";

// The settings' Skills screen: the list, or the skill opened. The app
// holds which one, so that it may give it an address.
export function SkillsSettings({
  port,
  org,
  open,
  show,
  openPage,
  browse,
}: {
  // The same object across draws.
  port: SkillsPort;
  org: string;
  open?: string;
  show: (skill?: string) => void;
  // Opens a skill's page in Cowork.
  openPage: (skill: string) => void;
  // Opens where public skills are browsed, where the app has it.
  browse?: () => void;
}) {
  return open ? (
    <SkillPage
      key={open}
      port={port}
      org={org}
      id={open}
      back={() => show()}
      openPage={openPage}
    />
  ) : (
    <SkillList
      port={port}
      org={org}
      show={show}
      openPage={openPage}
      browse={browse}
    />
  );
}
