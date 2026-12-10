import { BrandMark } from "@garam/design/components/brand-mark";
import type { ReactNode } from "react";

// The window's one route, so the brand's link home is a plain anchor.
function Home(props: {
  href: string;
  className?: string;
  children: ReactNode;
}) {
  return <a {...props} />;
}

// Shell is the frame every screen sits in: the top bar with the brand
// and the navigation, and the content column under it.
export function Shell({
  nav,
  account,
  children,
}: {
  nav?: ReactNode;
  account?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="flex h-screen flex-col">
      <header className="flex h-topbar shrink-0 items-center gap-4 border-b px-4">
        <nav aria-label="Main" className="flex items-center gap-4">
          <BrandMark
            linkComponent={Home}
            wordmark="garam"
            className="text-xl"
          />
          {nav}
        </nav>
        <div className="ml-auto">{account}</div>
      </header>
      <main className="flex-1 overflow-y-auto px-4 py-6">
        <div className="mx-auto flex max-w-2xl flex-col gap-4">{children}</div>
      </main>
    </div>
  );
}
