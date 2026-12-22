import { useEffect, useRef } from "react";

import { Button } from "../../ui/button";
import { useEnv } from "../env/env";
import { FileLine } from "./file-line";
import { SendingLine } from "./sending-line";
import { uploadsOf, useUploads } from "./upload";
import { useFiles } from "./use-files";

// What a page that holds a file draws in place of a body: the file, and
// a new one put in its place by whoever may write.
export function FilePage({
  page,
  version,
  readOnly,
}: {
  page: string;
  // The page's version as shown: the file is asked again when it moves,
  // as a new title or a return from the history does.
  version: number | undefined;
  readOnly: boolean;
}) {
  const { t, files: port, signedIn } = useEnv();
  const { files, put } = useFiles(port, [page], version);
  const sendings = useUploads(port).filter(
    (s) => "page" in s.target && s.target.page === page,
  );
  const picker = useRef<HTMLInputElement>(null);
  const done = sendings.find((s) => s.state === "done");

  useEffect(() => {
    if (!port || !done?.file) return;
    put(page, done.file);
    uploadsOf(port).drop(done.key);
  }, [port, done, page, put]);

  const file = files.get(page);
  if (!port || !file) return null;
  const replace = (chosen: File) =>
    uploadsOf(port).add([
      {
        host: page,
        after: null,
        target: { page, version: file.version },
        blob: chosen,
        who: signedIn,
      },
    ]);
  return (
    <div className="flex flex-col gap-1">
      <FileLine file={file} port={port} />
      {sendings.map((s) => (
        <SendingLine key={s.key} s={s} uploads={uploadsOf(port)} />
      ))}
      {!readOnly && (
        <>
          <input
            ref={picker}
            type="file"
            hidden
            onChange={(e) => {
              const chosen = e.target.files?.[0];
              // The same one may be chosen again.
              e.target.value = "";
              if (chosen) replace(chosen);
            }}
          />
          <Button
            variant="outline"
            size="sm"
            className="self-start touch:h-11"
            onClick={() => picker.current?.click()}
          >
            {t("file.replace")}
          </Button>
        </>
      )}
    </div>
  );
}
