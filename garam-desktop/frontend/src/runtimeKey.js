// The core refuses a call into Wails that does not carry the key of this
// start (ADR-0387 decision 8), which it hands the app's page alone once
// the page is ready. A call made before that waits for it. main.tsx
// imports this first, so no call is made around it.
(() => {
  const open = ["/wails/runtime.js", "/wails/transport.js", "/wails/custom.js"];
  const pageFetch = window.fetch.bind(window);
  let hand;
  const key = new Promise((resolve) => {
    hand = resolve;
  });
  window.garamRuntimeKey = hand;
  window.fetch = async (input, init) => {
    const url = new URL(
      input instanceof Request ? input.url : input,
      window.location.href,
    );
    // The origin of a wails: address reads as "null", so it is compared
    // by its parts.
    if (
      url.protocol !== window.location.protocol ||
      url.host !== window.location.host ||
      !url.pathname.startsWith("/wails/") ||
      open.includes(url.pathname)
    ) {
      return pageFetch(input, init);
    }
    const headers = new Headers(
      init?.headers ?? (input instanceof Request ? input.headers : undefined),
    );
    headers.set("X-Garam-Runtime-Key", await key);
    return pageFetch(input, { ...init, headers });
  };
})();
