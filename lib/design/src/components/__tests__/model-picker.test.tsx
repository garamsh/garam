import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { ModelPicker, type ModelPickerWords } from "../model-picker";

const words: ModelPickerWords = {
  choose: "Choose a model",
  search: "Search models",
  none: "No model found",
  recommended: "Recommended",
  other: "Other",
  gone: (model) => `${model} can no longer be used.`,
};

const models = ["claude-sonnet-5-6", "z-ai/glm-5.3", "acme/new-1"];

function control(): HTMLElement {
  return screen.getByRole("combobox");
}

describe("ModelPicker", () => {
  it("shows the chosen model by name and sends its ID", () => {
    const { container } = render(
      <ModelPicker
        name="model"
        models={models}
        value="claude-sonnet-5-6"
        onChange={() => {}}
        words={words}
      />,
    );
    expect(control().textContent).toContain("Claude Sonnet 5.6");
    expect(
      container.querySelector<HTMLInputElement>('input[name="model"]')?.value,
    ).toBe("claude-sonnet-5-6");
  });

  it("finds a model by its name and picks it from the keyboard", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(
      <ModelPicker
        models={models}
        value="claude-sonnet-5-6"
        onChange={onChange}
        words={words}
      />,
    );
    await user.tab();
    await user.keyboard("{Enter}");
    await user.keyboard("GLM");
    expect(screen.queryByRole("option", { name: /acme/ })).toBeNull();
    await user.keyboard("{Enter}");
    expect(onChange).toHaveBeenCalledWith("z-ai/glm-5.3");
    expect(screen.queryByRole("option")).toBeNull();
  });

  it("offers an ID it does not know by that ID", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(
      <ModelPicker
        models={models}
        value=""
        onChange={onChange}
        words={words}
      />,
    );
    await user.click(control());
    await user.click(screen.getByRole("option", { name: "acme/new-1" }));
    expect(onChange).toHaveBeenCalledWith("acme/new-1");
  });

  it("offers leaving the model to the engine where it may", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(
      <ModelPicker
        models={models}
        value="z-ai/glm-5.3"
        unset="The engine's own"
        onChange={onChange}
        words={words}
      />,
    );
    await user.click(control());
    await user.click(screen.getByRole("option", { name: "The engine's own" }));
    expect(onChange).toHaveBeenCalledWith("");
  });

  it("says when the model in use may not be used any more", () => {
    const { rerender } = render(
      <ModelPicker
        models={models}
        value="claude-sonnet-5-6"
        was="claude-opus-5-5"
        onChange={() => {}}
        words={words}
      />,
    );
    expect(screen.getByRole("status").textContent).toBe(
      "Claude Opus 5.5 can no longer be used.",
    );
    rerender(
      <ModelPicker
        models={models}
        value="z-ai/glm-5.3"
        was="z-ai/glm-5.3"
        onChange={() => {}}
        words={words}
      />,
    );
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("lists a model that does not work now, with why, and does not pick it", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(
      <ModelPicker
        models={models}
        unavailable={{ "z-ai/glm-5.3": "Its key was refused." }}
        value="claude-sonnet-5-6"
        onChange={onChange}
        words={words}
      />,
    );
    await user.click(control());
    const option = screen.getByRole("option", { name: /GLM 5.3/ });
    expect(option.textContent).toContain("Its key was refused.");
    expect(option.getAttribute("aria-disabled")).toBe("true");
    await user.click(option);
    expect(onChange).not.toHaveBeenCalled();
  });
});
