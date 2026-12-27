import * as React from "react"

import { cn } from "../lib/class-names"

// bare is a box drawn by what holds it: it has no border, background or
// ring of its own in either theme, and no resize handle.
const BARE =
  "flex field-sizing-content w-full resize-none bg-transparent text-base outline-none placeholder:text-muted-foreground focus-visible:ring-0 disabled:cursor-not-allowed disabled:opacity-50 md:text-sm"

function Textarea({
  className,
  variant = "field",
  ...props
}: React.ComponentProps<"textarea"> & { variant?: "field" | "bare" }) {
  return (
    <textarea
      data-slot="textarea"
      className={cn(
        variant === "bare"
          ? BARE
          : "flex field-sizing-content min-h-16 w-full rounded-lg border border-input bg-transparent px-2 py-2 text-base transition-colors outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:bg-input/50 disabled:opacity-50 aria-invalid:border-destructive aria-invalid:ring-3 aria-invalid:ring-destructive/20 md:text-sm dark:bg-input/30 dark:disabled:bg-input/80 dark:aria-invalid:border-destructive/50 dark:aria-invalid:ring-destructive/40",
        className
      )}
      {...props}
    />
  )
}

export { Textarea }
