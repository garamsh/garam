// A picture of the page that nothing changes and nobody reaches, for the
// moment between the page's end and the window that takes its place.
export function stillOf(body: HTMLElement) {
  const still = document.createElement("div");
  still.setAttribute("inert", "");
  still.className = "contents **:animate-none **:transition-none";
  const scrolled: [Element, number, number][] = [];
  const copy = (from: Element) => {
    const to = from.cloneNode(true) as Element;
    const old = [from, ...from.querySelectorAll("*")];
    const made = [to, ...to.querySelectorAll("*")];
    old.forEach((one, i) => {
      const now = made[i];
      if (one.scrollTop || one.scrollLeft)
        scrolled.push([now, one.scrollTop, one.scrollLeft]);
      // A clone takes the attributes alone.
      if (
        one instanceof HTMLInputElement ||
        one instanceof HTMLTextAreaElement ||
        one instanceof HTMLSelectElement
      )
        (now as typeof one).value = one.value;
      if (one instanceof HTMLInputElement)
        (now as HTMLInputElement).checked = one.checked;
      if (one instanceof HTMLCanvasElement && one.width && one.height)
        (now as HTMLCanvasElement).getContext("2d")?.drawImage(one, 0, 0);
      // It would load anew what it shows.
      if (one instanceof HTMLIFrameElement) now.removeAttribute("src");
    });
    return to;
  };
  for (const child of body.children)
    if (!(child instanceof HTMLScriptElement)) still.append(copy(child));
  // The word of the change stands where the notices do.
  still.querySelector('[data-slot="toaster"]')?.remove();
  return {
    show: () => {
      body.append(still);
      for (const [box, top, left] of scrolled) {
        box.scrollTop = top;
        box.scrollLeft = left;
      }
    },
    end: () => still.remove(),
  };
}
