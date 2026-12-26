import { useState } from "react";

import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";
import { SkillDialog } from "./dialog";
import { useEnv } from "./env";
import type { OwnSkill } from "./library-port";
import type { SkillText } from "./port";

// The bounds of ADR-0429.
const NAME = 100;
const SUMMARY = 200;

const FIELD = "flex flex-col gap-1.5 text-sm font-medium";

// Writes a skill, or changes one written here.
export function WriteDialog({
  own,
  save,
  close,
  late,
}: {
  // Absent for a new one.
  own?: OwnSkill;
  save: (
    text: SkillText & { id?: string; sha256?: string },
  ) => Promise<unknown>;
  close: (done: boolean) => void;
  late: () => void;
}) {
  const { t } = useEnv();
  const [name, setName] = useState(own?.name ?? "");
  const [summary, setSummary] = useState(own?.summary ?? "");
  const [body, setBody] = useState(own?.body ?? "");
  return (
    <SkillDialog
      title={t(own ? "library.edit" : "library.new.write")}
      action={t("library.save")}
      complete={name.trim() !== "" && body.trim() !== ""}
      run={() =>
        save({
          id: own?.id,
          sha256: own?.sha256,
          name: name.trim(),
          summary: summary.trim(),
          body,
        })
      }
      close={close}
      late={late}
    >
      <label className={FIELD}>
        {t("skills.new.name")}
        <Input
          autoFocus
          maxLength={NAME}
          value={name}
          onChange={(event) => setName(event.target.value)}
        />
      </label>
      <label className={FIELD}>
        {t("library.write.summary")}
        <Input
          maxLength={SUMMARY}
          value={summary}
          onChange={(event) => setSummary(event.target.value)}
        />
      </label>
      <label className={FIELD}>
        {t("library.write.body")}
        <Textarea
          className="max-h-80 min-h-40"
          value={body}
          onChange={(event) => setBody(event.target.value)}
        />
      </label>
    </SkillDialog>
  );
}
