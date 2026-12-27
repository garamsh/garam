import type { CoworkSpace } from "../core/coworkCore";
import type { Port } from "./coworkPort";

// Copies a page to the row after it and answers the copy's ID. The
// page's own definitions go with it, and their values; what its parent
// defines the copy has from there.
export async function duplicatePage(
  port: Port,
  cowork: CoworkSpace,
  id: string,
  nameOf: (title: string) => string,
) {
  const from = await port.getPage(id);
  const made = await port.createPage(from.parent, id);
  await port.changePage(
    made.id,
    { title: nameOf(from.title), blocks: from.blocks },
    made.version,
  );
  const ownProperties = port.stored(id)?.sheet.ownProperties;
  if (ownProperties?.length) {
    const copy = await cowork.pages.get(made.id);
    await cowork.pages.setSheet(
      made.id,
      { ...copy.sheet, ownProperties },
      copy.version,
    );
    const values = Object.fromEntries(
      Object.entries(from.values).filter(([prop]) =>
        ownProperties.some((d) => d.id === prop),
      ),
    );
    if (Object.keys(values).length) await port.setPageValues(made.id, values);
  }
  return made.id;
}
