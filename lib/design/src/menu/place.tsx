import type { ComponentPropsWithRef } from "react";

import { useEnv } from "./env";

// Where a part of the menu leads: an address, for an app whose screens
// have one, or what the app does instead.
export interface MenuPlace {
  href?: string;
  onSelect?: () => void;
}

// A link where the place has an address and the app draws links, and a
// button elsewhere, so the two look and answer the same.
export function Place({
  to,
  onClick,
  ...props
}: { to: MenuPlace } & Omit<ComponentPropsWithRef<"a">, "href">) {
  const Link = useEnv().link;
  const linked = !!Link && to.href !== undefined;
  const click = (event: React.MouseEvent<HTMLAnchorElement>) => {
    onClick?.(event);
    // A link clicked to open elsewhere leaves this screen as it was.
    const elsewhere =
      linked &&
      (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey);
    if (!elsewhere) to.onSelect?.();
  };
  if (linked) {
    return <Link {...props} href={to.href!} onClick={click} />;
  }
  return (
    <button
      type="button"
      {...(props as ComponentPropsWithRef<"button">)}
      onClick={click as unknown as React.MouseEventHandler<HTMLButtonElement>}
    />
  );
}
