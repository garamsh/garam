import { cn } from "../../../lib/class-names";
import type { FileViewProps } from "../registry";
import { useAddress } from "./address";

export function Video({ file, port, large, fail }: FileViewProps) {
  const address = useAddress(port, file.page, fail);
  if (!address) return null;
  return (
    <video
      src={address}
      aria-label={file.name}
      controls
      preload="metadata"
      onError={fail}
      className={cn("w-full rounded-md", large ? "max-h-[75vh]" : "max-h-80")}
    />
  );
}

export function Sound({ file, port, fail }: FileViewProps) {
  const address = useAddress(port, file.page, fail);
  if (!address) return null;
  return (
    <audio
      src={address}
      aria-label={file.name}
      controls
      preload="metadata"
      onError={fail}
      className="w-full"
    />
  );
}
