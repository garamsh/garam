import { expect, test } from "vitest";

import { translate } from "../i18n";
import { taskName } from "./state";

const say = (summary: string) =>
  taskName(summary, (key, values) => translate("ko", key, values));

test.each([
  ["Message", "메시지"],
  ["Message from Noor", "Noor의 메시지"],
  ["Plan the week", "Plan the week"],
])("says the daemon's %s as %s", (summary, said) => {
  expect(say(summary)).toBe(said);
});
