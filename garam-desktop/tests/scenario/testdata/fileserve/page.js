// The app's page of the fileserve scenario: it uses the port as the
// screens will, then frames documents that try to reach a bound call.
import { Call } from "/wails/runtime.js";

const set = window.probeSet;
const report = { media: {}, frames: {} };
const call = (method, ...args) => Call.ByName(set.probe + method, ...args);

const within = (ms, promise) =>
  Promise.race([
    promise,
    new Promise((_, reject) =>
      setTimeout(() => reject(new Error("timed out")), ms),
    ),
  ]);

const once = (target, event) =>
  within(
    10000,
    new Promise((resolve, reject) => {
      target.addEventListener(event, resolve, { once: true });
      target.addEventListener(
        "error",
        () => reject(new Error(target.error?.message ?? "error")),
        { once: true },
      );
    }),
  );

const measure = async (name, what) => {
  try {
    report.media[name] = String(await what());
  } catch (err) {
    report.media[name] = "failed: " + err.message;
  }
};

async function picture() {
  const img = document.createElement("img");
  const loaded = once(img, "load");
  img.src = set.picture;
  document.body.append(img);
  await loaded;
  return `${img.naturalWidth}x${img.naturalHeight}`;
}

// Plays the video, then seeks near its end and plays on from there.
async function video(src) {
  const el = document.createElement("video");
  el.muted = true;
  const loaded = once(el, "loadedmetadata");
  el.src = src;
  document.body.append(el);
  await loaded;
  await within(10000, el.play());
  await once(el, "timeupdate");
  const seeked = once(el, "seeked");
  el.currentTime = 4;
  await seeked;
  await within(
    10000,
    new Promise((resolve) => {
      el.addEventListener("timeupdate", () => {
        if (el.currentTime > 4.2) resolve();
      });
    }),
  );
  el.pause();
  return "played past the seek";
}

await measure("call", () => call("Reach", "page"));
await measure("picture", picture);
await measure("webm", () => video(set.webm));
await measure("mp4", () => video(set.mp4));
await measure("text", async () => (await fetch(set.text)).text());
await measure("range", async () => {
  const res = await fetch(set.text, { headers: { Range: "bytes=2-5" } });
  return `${res.status} ${res.headers.get("Content-Range")} ${await res.text()}`;
});
await measure("send", async () => {
  const res = await fetch(set.send, { method: "PUT", body: "from the page" });
  return res.status;
});
// The export's print frame, as CoworkShare.tsx makes it.
await measure("print", async () => {
  const frame = document.createElement("iframe");
  frame.setAttribute("sandbox", "allow-modals allow-same-origin");
  const loaded = once(frame, "load");
  frame.srcdoc = "<p>printed</p>";
  document.body.append(frame);
  await loaded;
  return frame.contentDocument.body.textContent;
});

window.addEventListener("message", (event) => {
  if (event.data?.probe) report.frames[event.data.probe] = event.data.said;
});

// A served frame comes from the port under its own policy. A bare one
// has no policy of its own, so the app's two blocks alone stand before
// it.
for (const [name, source] of Object.entries(set.served)) {
  const frame = document.createElement("iframe");
  frame.setAttribute("sandbox", "allow-scripts");
  frame.referrerPolicy = "no-referrer";
  frame.src = source;
  frame.dataset.name = name;
  document.body.append(frame);
}
for (const source of Object.values(set.bare)) {
  const frame = document.createElement("iframe");
  frame.setAttribute("sandbox", "allow-scripts");
  frame.srcdoc = source;
  document.body.append(frame);
}

// What a frame reaches it reaches at once. The variants without a block
// show that this is long enough.
await new Promise((resolve) => setTimeout(resolve, 4000));
await call("Done", JSON.stringify(report));
