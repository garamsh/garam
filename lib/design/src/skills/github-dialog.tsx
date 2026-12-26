import { useRef, useState } from "react";

import { Input } from "../ui/input";
import { SkillDialog } from "./dialog";
import { useEnv } from "./env";
import type { LibraryPort, SkillPreview } from "./library-port";

// The window stays to have one of several skills chosen.
const CHOOSE = new Error("choose");

export function GithubDialog({
  preview,
  shown,
  close,
}: {
  preview: NonNullable<LibraryPort["preview"]>;
  // The text read, to be shown before it is added.
  shown: (preview: SkillPreview) => void;
  close: () => void;
}) {
  const { t } = useEnv();
  const [url, setUrl] = useState("");
  const [paths, setPaths] = useState<string[]>();
  const [path, setPath] = useState<string>();
  const read = useRef<SkillPreview>(undefined);
  return (
    <SkillDialog
      narrow
      title={t("library.new.github")}
      action={t("library.github.read")}
      complete={url.trim() !== "" && (!paths || path !== undefined)}
      run={async () => {
        const of = await preview({ kind: "github", url: url.trim(), path });
        if (of && "choose" in of) {
          setPaths(of.choose);
          throw CHOOSE;
        }
        read.current = of;
      }}
      refused={(error) => (error === CHOOSE ? "" : undefined)}
      close={(done) => {
        close();
        if (done && read.current) shown(read.current);
      }}
    >
      <label className="flex flex-col gap-1.5 text-sm font-medium">
        {t("library.github.address")}
        <Input
          autoFocus
          type="url"
          placeholder="https://github.com/"
          value={url}
          onChange={(event) => {
            setUrl(event.target.value);
            setPaths(undefined);
            setPath(undefined);
          }}
        />
      </label>
      {paths && (
        <fieldset className="flex max-h-60 flex-col overflow-y-auto">
          <legend className="mb-1.5 text-sm font-medium">
            {t("library.github.choose")}
          </legend>
          {paths.map((one) => (
            <label
              key={one}
              className="flex min-h-11 shrink-0 items-center gap-3 rounded-row px-3 text-sm wrap-anywhere has-checked:bg-muted"
            >
              <input
                type="radio"
                name="skill-path"
                checked={path === one}
                onChange={() => setPath(one)}
              />
              {one}
            </label>
          ))}
        </fieldset>
      )}
    </SkillDialog>
  );
}
