import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { fireEvent, render, screen } from "@testing-library/react";
import { createPortal } from "react-dom";
import { describe, expect, it, vi } from "vitest";

import { rowPress } from "../row-press";

const SRC = resolve(import.meta.dirname, "../..");

describe("rowPress", () => {
  it("opens on the row and not on its controls", () => {
    const open = vi.fn();
    render(
      <table>
        <tbody>
          <tr onClick={rowPress(open)}>
            <td>cell</td>
            <td>
              <input type="checkbox" aria-label="pick" />
              <button type="button">more</button>
              {createPortal(<div>menu item</div>, document.body)}
            </td>
          </tr>
        </tbody>
      </table>,
    );

    fireEvent.click(screen.getByRole("checkbox"));
    fireEvent.click(screen.getByRole("button"));
    fireEvent.click(screen.getByText("menu item"));
    expect(open).not.toHaveBeenCalled();

    fireEvent.click(screen.getByText("cell"));
    expect(open).toHaveBeenCalledOnce();
  });

  // jsdom lays nothing out, so the source is what is read: WebKit does not
  // position against a table row, which leaves a stretched press area
  // covering the whole table.
  it("is what a table uses instead of a stretched press area", () => {
    const stretched = readdirSync(SRC, { recursive: true, encoding: "utf8" })
      .filter((file) => file.endsWith(".tsx") && !file.includes("__tests__"))
      .filter((file) => {
        const source = readFileSync(resolve(SRC, file), "utf8");
        return (
          /<(tr|TableRow)\b/.test(source) &&
          /\b(after|before):inset-0\b/.test(source)
        );
      });

    expect(stretched).toEqual([]);
  });
});
