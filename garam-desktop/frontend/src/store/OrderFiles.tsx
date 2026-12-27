import { Button } from "@garam/design/ui/button";

import { message } from "../lib/message";
import { useT } from "../i18n";
import type { FileContent, OrderFile } from "../core/shop";
import { saveContent, sizeText } from "./shopFiles";
import { useState } from "react";

// The files of an order of one role, each one a download; where remove
// is given, each also takes back a handed-over file. A read that fails
// is said under the list.
export function OrderFiles({
  files,
  read,
  remove,
  removeLabel,
}: {
  files: OrderFile[];
  read: (file: string) => Promise<FileContent>;
  remove?: (file: string) => Promise<void>;
  removeLabel?: (name: string) => string;
}) {
  const t = useT();
  const [failure, setFailure] = useState<string>();
  const act = (run: () => Promise<void>) => {
    setFailure(undefined);
    run().catch((error) => setFailure(message(error)));
  };
  return (
    <div className="flex flex-col gap-1">
      <ul className="flex flex-col gap-1 text-sm">
        {files.map((file) => (
          <li key={file.id} className="flex items-center gap-2">
            <Button
              type="button"
              variant="link"
              size="sm"
              aria-label={t("shop.order.download", { name: file.name })}
              onClick={() =>
                act(async () => saveContent(file.name, await read(file.id)))
              }
            >
              {file.name}
            </Button>
            <span className="text-xs text-muted-foreground">
              {sizeText(t, file.size)}
            </span>
            {remove && removeLabel && (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => act(() => remove(file.id))}
              >
                {removeLabel(file.name)}
              </Button>
            )}
          </li>
        ))}
      </ul>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </div>
  );
}
