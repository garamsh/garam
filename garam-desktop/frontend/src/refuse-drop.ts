// A file or an address let go where nothing takes it is opened by the
// engine in the app's place, with no way back. WebKitGTK names a
// dragged file "text/uri-list" alone and hands the page no File
// (WebKit bug 323277), so the screens' own drop never takes it there.
export function refuseDrop(target: Window) {
  const refuse = (e: DragEvent) => {
    const types = e.dataTransfer?.types;
    if (e.defaultPrevented || !types) return;
    if (!types.includes("Files") && !types.includes("text/uri-list")) return;
    e.preventDefault();
    e.dataTransfer!.dropEffect = "none";
  };
  target.addEventListener("dragover", refuse);
  return () => target.removeEventListener("dragover", refuse);
}
