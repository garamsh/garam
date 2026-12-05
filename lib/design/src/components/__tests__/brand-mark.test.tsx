import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { ReactNode } from "react";

import { BrandMark } from "../brand-mark";

function RouterLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <a href={href} data-router-link>
      {children}
    </a>
  );
}

describe("BrandMark", () => {
  it("links home through the link component the app supplies", () => {
    render(<BrandMark linkComponent={RouterLink} />);

    const link = screen.getByRole("link", { name: "GARAM" });
    expect(link).toHaveAttribute("href", "/");
    expect(link).toHaveAttribute("data-router-link");
  });
});
