import { useEffect, useState } from "react";

import type { FilePort } from "./port";

// Whether files can be kept at all: what asks for one is drawn until the
// server says none can.
export function useKeeps(port: FilePort | undefined): boolean {
  const [keeps, setKeeps] = useState(true);
  useEffect(() => {
    if (!port) return;
    let current = true;
    port.room().then(
      (room) => current && setKeeps(room.usable),
      // Not read is not refused: an upload then says why it failed.
      () => {},
    );
    return () => {
      current = false;
    };
  }, [port]);
  return keeps;
}
