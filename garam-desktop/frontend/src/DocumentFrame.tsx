// What the frame's own document allows (ADR-0221): no script, no
// connection and nothing loaded from anywhere, but an image whose bytes
// it carries and the style the frame writes itself. A frame from
// srcdoc keeps the policy of the page around it too.
export const FRAME_POLICY = [
  "default-src 'none'",
  "img-src data:",
  "style-src 'unsafe-inline'",
  "base-uri 'none'",
  "form-action 'none'",
].join("; ");

// The frame's own look: the reading column, in the desktop's colour
// scheme, which the page follows too.
const FRAME_STYLE = [
  ":root{color-scheme:light dark;font-family:system-ui,sans-serif;font-size:14px;line-height:1.6}",
  "body{margin:0;padding:16px;overflow-wrap:anywhere}",
  "img{max-width:100%;height:auto}",
  "table{border-collapse:collapse}",
  "th,td{border:1px solid color-mix(in srgb,currentColor 25%,transparent);padding:4px 8px}",
  "pre{white-space:pre-wrap}",
  "pre,code{font-family:ui-monospace,monospace}",
].join("");

// frameDocument is the whole document the frame shows: the policy and
// the look first, then the HTML the core kept, which holds no head of
// its own.
export function frameDocument(html: string): string {
  return (
    "<!doctype html><html><head>" +
    '<meta charset="utf-8">' +
    `<meta http-equiv="Content-Security-Policy" content="${FRAME_POLICY}">` +
    '<meta name="referrer" content="no-referrer">' +
    `<style>${FRAME_STYLE}</style>` +
    `</head><body>${html}</body></html>`
  );
}

// A document's HTML in a frame sandboxed of everything: its document has
// an origin of its own, so nothing in it reaches the page or the core's
// methods, and it runs no script, sends no form, opens no window and
// does not move the page. The core keeps no link, refresh or form in
// the HTML, so it does not move itself either.
export function DocumentFrame({
  title,
  html,
}: {
  title: string;
  html: string;
}) {
  return (
    <iframe
      title={title}
      sandbox=""
      referrerPolicy="no-referrer"
      srcDoc={frameDocument(html)}
      className="h-[70vh] w-full rounded-xl border bg-card"
    />
  );
}
