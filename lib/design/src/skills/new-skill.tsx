import { useState } from "react";

import { Input } from "../ui/input";
import { SkillDialog } from "./dialog";
import { useEnv } from "./env";

// The name's longest.
const MOST = 100;

export function NewSkill({
  create,
  close,
}: {
  create: (title: string) => Promise<unknown>;
  close: (done: boolean) => void;
}) {
  const { t } = useEnv();
  const [title, setTitle] = useState("");
  return (
    <SkillDialog
      title={t("skills.new")}
      action={t("skills.create")}
      complete={title.trim() !== ""}
      run={() => create(title.trim())}
      close={close}
    >
      <label className="flex flex-col gap-1.5 text-sm font-medium">
        {t("skills.new.name")}
        <Input
          autoFocus
          maxLength={MOST}
          value={title}
          onChange={(event) => setTitle(event.target.value)}
        />
      </label>
    </SkillDialog>
  );
}
