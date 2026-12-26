// No more than this many previews are read at once.
export const AT_ONCE = 6;

let reading = 0;
const waiting: (() => void)[] = [];

// Runs `start` as soon as fewer than AT_ONCE are being read, and
// answers what gives the place back: once, whether it started or not.
export function enter(start: () => void): () => void {
  let state: "waiting" | "reading" | "left" = "waiting";
  const run = () => {
    state = "reading";
    reading++;
    start();
  };
  if (reading < AT_ONCE) run();
  else waiting.push(run);
  return () => {
    if (state === "waiting") waiting.splice(waiting.indexOf(run), 1);
    else if (state === "reading") {
      reading--;
      waiting.shift()?.();
    }
    state = "left";
  };
}
