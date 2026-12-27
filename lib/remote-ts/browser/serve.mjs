// The check of keys.mjs for a browser that a person drives: a page with
// a button to make the keys and one to check them after the browser was
// quit. It shows the names of lost keys and never a key.
import { serve } from "./server.mjs";

// IndexedDB belongs to an origin, so the port is the same every time.
const PORT = 8787;

const HTML = `<!doctype html>
<title>Device keys check</title>
<h1>Device keys check</h1>
<p><button id="make">1. Make keys</button></p>
<p>Then quit the browser completely, open it again, open this page and
press:</p>
<p><button id="use">2. Check after restart</button></p>
<pre id="result"></pre>
<script src="/page.js"></script>
<script>
  const result = document.getElementById("result");
  const names = (lost) => lost.join(", ") || "none";

  function show(lines) {
    result.textContent = [...lines, "", navigator.userAgent].join("\\n");
  }

  async function run(step) {
    result.textContent = "Working...";
    try {
      show(await step());
    } catch (error) {
      show(["ERROR: " + error.name + ": " + error.message]);
    }
  }

  document.getElementById("make").onclick = () =>
    run(async () => {
      const made = await device.make();
      return ["Made. Keys lost at once: " + names(made.lost)];
    });

  document.getElementById("use").onclick = () =>
    run(async () => {
      const found = await device.use();
      const lines = ["Keys lost after restart: " + names(found.lost)];
      if (found.lost.length > 0) return lines;
      const works =
        found.opened === found.plain &&
        found.copied === found.plain &&
        found.signedBefore &&
        found.signsStill;
      return [
        ...lines,
        "Keys still of use: " + (works ? "yes" : "NO"),
        "Keys that can be exported: " +
          (found.extractable + found.exportable.length === 0 ? "none" : "SOME"),
      ];
    });
</script>
`;

await serve(HTML, PORT);
console.log(`Open http://127.0.0.1:${PORT}/ in the browser to check.`);
console.log("Press Ctrl+C here when done.");
