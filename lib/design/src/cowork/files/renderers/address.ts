import { useEffect, useState } from "react";

import type { FilePort } from "../port";

export function useAddress(
  port: FilePort,
  page: string,
  fail: () => void,
): string | undefined {
  const [address, setAddress] = useState<string>();
  useEffect(() => {
    let current = true;
    port.readAddress(page).then(
      (got) => current && setAddress(got),
      () => current && fail(),
    );
    return () => {
      current = false;
    };
  }, [port, page, fail]);
  return address;
}
