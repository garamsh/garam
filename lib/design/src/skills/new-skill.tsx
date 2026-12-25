import { useRef, useState } from "react";

import { Input } from "../ui/input";
import { SkillDialog } from "./dialog";
import { useEnv } from "./env";

// The name's longest.
const MOST = 100;

export function NewSkill({
  create,
  made,
  close,
  late,
}: {
  create: (title: string) => Promise<{ id: string }>;
  made: (skill: string) => void;
  close: () => void;
  late: () => void;
}) {
  const { t } = useEnv();
  const [title, setTitle] = useState("");
  const id = useRef("");
  return (
    <SkillDialog
      title={t("skills.new")}
      action={t("skills.create")}
      complete={title.trim() !== ""}
      run={async () => {
        id.current = (await create(title.trim())).id;
      }}
      close={(done) => {
        close();
        if (done) made(id.current);
      }}
      late={late}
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
