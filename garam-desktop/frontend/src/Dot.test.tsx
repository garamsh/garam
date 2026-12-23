import { render } from "@testing-library/react";
import { expect, test } from "vitest";

import { Dot } from "./Dot";
import { botStateWord } from "./state";

test("says nothing of a bot nothing has reported on", () => {
  const { container } = render(<Dot kind="unreported" />);
  expect(container.innerHTML).toBe("");
  expect(botStateWord("unreported", (word) => word)).toBe("");
});
