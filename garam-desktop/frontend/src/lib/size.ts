// A size as macOS counts it: whole megabytes, and gigabytes to one
// place. A no-break space keeps a figure and its unit on one line.
export function sizeOf(bytes: number): string {
  if (bytes < 1e9) return `${Math.round(bytes / 1e6)}\u00a0MB`;
  return `${(bytes / 1e9).toFixed(1)}\u00a0GB`;
}
