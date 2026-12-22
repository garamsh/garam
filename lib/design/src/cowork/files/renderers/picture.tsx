import { cn } from "../../../lib/utils";
import type { FileViewProps } from "../registry";
import { useAddress } from "./address";

export function Picture({ file, port, large, fail }: FileViewProps) {
  const address = useAddress(port, file.page, fail);
  if (!address) return null;
  return (
    // eslint-disable-next-line @next/next/no-img-element -- the port's own address, which next/image does not serve
    <img
      src={address}
      alt={file.name}
      onError={fail}
      className={cn(
        "max-w-full rounded-md object-contain",
        large ? "max-h-[75vh]" : "max-h-80",
      )}
    />
  );
}
