import { useState } from "react";

import { SettingsButton, SettingsPage } from "../settings/frame";
import { useEnv } from "./env";
import { NewSkill } from "./new-skill";
import type { SkillsPort } from "./port";

// What the skills' row opens while the organization has none.
export function SkillsStart({
  port,
  org,
  openPage,
}: {
  port: SkillsPort;
  org: string;
  openPage: (skill: string) => void;
}) {
  const { t } = useEnv();
  const [making, setMaking] = useState(false);
  return (
    <div className="px-4 pt-10 md:px-10">
      <SettingsPage
        title={t("skills.title")}
        action={
          <SettingsButton onClick={() => setMaking(true)}>
            {t("skills.new")}
          </SettingsButton>
        }
      >
        {null}
      </SettingsPage>
      {making && (
        <NewSkill
          create={(title) => port.create(org, title)}
          made={openPage}
          close={() => setMaking(false)}
          // Nothing here lists it: the tree reads its pages itself.
          late={() => {}}
        />
      )}
    </div>
  );
}
