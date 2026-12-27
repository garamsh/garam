import { Button } from "@garam/design/ui/button";
import { useContext } from "react";

import { useT } from "../i18n";
import { ConnectorsOpener } from "../lib/connectorsOpener";

// The way to where a model key is made, where the screen has one.
export function AddKey() {
  const t = useT();
  const open = useContext(ConnectorsOpener);
  if (!open) return null;
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      className="self-start"
      onClick={open}
    >
      {t("key.add")}
    </Button>
  );
}
