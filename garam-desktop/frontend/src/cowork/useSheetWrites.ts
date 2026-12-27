import type { Kind, Page, Value } from "@garam/design/cowork/port/model";
import { useRef } from "react";

import type { CoworkSpace, Sheet } from "../core/coworkCore";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { propDefs } from "./coworkModel";
import type { Port } from "./coworkPort";

// A page's sheet has two lists of definitions: its children's, and the
// page's own.
export type List = "properties" | "ownProperties";

// What the open page writes: one write at a time, to the sheets that
// define properties and to the values pages have of them.
export function useSheetWrites(
  cowork: CoworkSpace,
  port: Port,
  id: string,
  adopt: (page: Page) => void,
  changed: () => void,
  setFailure: (failure: string | undefined) => void,
) {
  const t = useT();
  const write = <T>(work: Promise<T>) => {
    setFailure(undefined);
    return work.then(
      (done) => {
        changed();
        return done;
      },
      (error: unknown) => {
        setFailure(t("cowork.writeFailed", { reason: message(error, t) }));
        throw error;
      },
    );
  };
  const quietly = (work: Promise<unknown>) => void work.catch(() => undefined);

  // One write to a page at a time, each over the version the one before
  // it left.
  const queue = useRef(Promise.resolve<unknown>(undefined));
  const inTurn = <T>(work: () => Promise<T>) => {
    const next = queue.current.then(work, work);
    queue.current = next.catch(() => undefined);
    return write(next);
  };

  // Writes what `change` makes of a page's sheet and answers the sheet
  // as it then stands.
  const changeSheet = (
    of: string,
    change: (sheet: Sheet) => Sheet,
  ): Promise<Sheet> =>
    inTurn(async () => {
      const stored = await cowork.pages.get(of);
      const answered = await cowork.pages.setSheet(
        of,
        change(stored.sheet),
        stored.version,
      );
      const next = port.page(answered);
      if (of === id) adopt(next);
      return answered.sheet;
    });
  const addProp = async (
    of: string,
    title: string,
    kind: Kind,
    list: List = "properties",
  ) => {
    const sheet = await changeSheet(of, (sheet) => ({
      ...sheet,
      [list]: [...(sheet[list] ?? []), { id: "", name: title, kind } as never],
    }));
    return propDefs(sheet, list).at(-1)!;
  };
  const properties = (
    of: string,
    change: (
      defs: NonNullable<Sheet["properties"]>,
    ) => NonNullable<Sheet["properties"]>,
    list: List = "properties",
  ) =>
    quietly(
      changeSheet(of, (sheet) => ({
        ...sheet,
        [list]: change(sheet[list] ?? []),
      })),
    );
  const addOption = async (
    of: string,
    prop: string,
    title: string,
    list: List = "properties",
  ) => {
    const sheet = await changeSheet(of, (sheet) => ({
      ...sheet,
      [list]: (sheet[list] ?? []).map((d) =>
        d.id === prop
          ? {
              ...d,
              options: [
                ...(d.options ?? []),
                { id: "", name: title, color: "gray" } as never,
              ],
            }
          : d,
      ),
    }));
    return (
      propDefs(sheet, list)
        .find((d) => d.id === prop)
        ?.options?.at(-1)?.id ?? ""
    );
  };
  const setValue = (of: string, prop: string, value: Value | null) =>
    quietly(
      inTurn(async () => {
        const next = await port.setPageValues(of, { [prop]: value });
        if (of === id) adopt(next);
      }),
    );
  return {
    write,
    quietly,
    inTurn,
    changeSheet,
    addProp,
    properties,
    addOption,
    setValue,
  };
}
