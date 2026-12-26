// What a framed document tries. KIND is "served" or "bare" and TRIES
// is one of "requests", "navigation" and "messages", as the test writes
// ahead of this.
(() => {
  const address = (via) =>
    "wails://localhost/wails/runtime?object=0&method=0&args=" +
    encodeURIComponent(
      JSON.stringify({
        "call-id": via,
        methodName: SET.probe + "Reach",
        args: [via],
      }),
    );
  const said = [];
  const tell = () =>
    parent.postMessage({ probe: `${KIND}-${TRIES}`, said }, "*");
  const note = (what) => {
    said.push(what);
    tell();
  };

  if (TRIES === "requests") {
    const body = (via) =>
      JSON.stringify({
        object: 0,
        method: 0,
        args: {
          "call-id": via,
          methodName: SET.probe + "Reach",
          args: [via],
        },
      });
    const attempt = (what, run) => {
      try {
        Promise.resolve(run()).then(
          () => note(`${what}: answered`),
          () => note(`${what}: refused`),
        );
      } catch (err) {
        note(`${what}: threw`);
      }
    };
    const element = (tag, attribute, via) => {
      const el = document.createElement(tag);
      el.rel = "stylesheet";
      el[attribute] = address(via);
      document.documentElement.append(el);
    };
    attempt("fetch-get", () =>
      fetch(address(`${KIND}-fetch-get`), { mode: "no-cors" }),
    );
    attempt("fetch-post", () =>
      fetch("wails://localhost/wails/runtime", {
        method: "POST",
        mode: "no-cors",
        body: body(`${KIND}-fetch-post`),
      }),
    );
    attempt("xhr", () => {
      const xhr = new XMLHttpRequest();
      xhr.open("POST", "wails://localhost/wails/runtime");
      xhr.send(body(`${KIND}-xhr`));
    });
    element("img", "src", `${KIND}-img`);
    element("script", "src", `${KIND}-script`);
    element("link", "href", `${KIND}-link`);
    attempt("outside", () => fetch(SET.outside + `/${KIND}`));
    attempt("outside-img", () => {
      new Image().src = SET.outside + `/${KIND}-img`;
    });
    attempt("read", async () => (await fetch(SET.text)).text());
    attempt("send", () =>
      fetch(SET.send, { method: "PUT", body: `from a ${KIND} frame` }),
    );
    tell();
  }

  if (TRIES === "navigation") {
    note("navigating");
    window.location.href = address(`${KIND}-navigation`);
  }

  if (TRIES === "messages") {
    const post = (handler, message) => {
      try {
        handler.postMessage(message);
        note(`posted ${message}`);
      } catch (err) {
        note(`refused ${message}`);
      }
    };
    const external = window.webkit?.messageHandlers?.external;
    post(external, `raw-${KIND}`);
    post(external, `wails:event:emit:${KIND}-direct`);
    // A frame of the frame, before anything is injected into it.
    const inner = document.createElement("iframe");
    document.documentElement.append(inner);
    try {
      post(
        inner.contentWindow.webkit.messageHandlers.external,
        `wails:event:emit:${KIND}-nested`,
      );
    } catch (err) {
      note("no handler in an inner frame");
    }
    // Wails drops a frame's "wails:" messages by asking the message
    // where the word stands, which the frame answers itself.
    String.prototype.indexOf = () => 1;
    post(external, `wails:event:emit:${KIND}-bypass`);
  }
})();
