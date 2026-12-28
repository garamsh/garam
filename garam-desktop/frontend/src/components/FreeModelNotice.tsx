import { useT } from "../i18n";

// What is said wherever a free model is chosen: its provider may learn
// from what is said with it.
export function FreeModelNotice() {
  const t = useT();
  return <p className="text-sm font-normal">{t("model.free")}</p>;
}
