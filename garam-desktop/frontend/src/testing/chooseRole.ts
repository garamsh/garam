import { fireEvent, screen } from "@testing-library/react";

// Chooses a role on the new bot's form, which asks for one before it
// shows anything else. A card that holds one already is unfolded first.
export const chooseRole = (name: RegExp = /^(Custom(?!er)|직접 쓰기)/) => {
  const change = screen.queryByRole("button", { name: /^(Change|변경)$/ });
  if (change) fireEvent.click(change);
  fireEvent.click(screen.getByRole("radio", { name }));
};
