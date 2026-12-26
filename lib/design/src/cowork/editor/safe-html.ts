import { safeHref } from "./caret";

const KEPT = new Set([
  "B",
  "STRONG",
  "I",
  "EM",
  "S",
  "STRIKE",
  "DEL",
  "CODE",
  "BR",
]);
// Elements whose content is not words of the line.
const DROPPED = new Set([
  "SCRIPT",
  "STYLE",
  "TEMPLATE",
  "IFRAME",
  "OBJECT",
  "NOSCRIPT",
  "TITLE",
  "TEXTAREA",
  "SELECT",
]);

// A document that loads and runs nothing. The body is opened by hand:
// a parser drops the spaces a line begins with otherwise.
const parse = (html: string) =>
  new DOMParser().parseFromString(`<body>${html}`, "text/html").body;

function shell(from: Element): HTMLElement | null {
  if (KEPT.has(from.tagName)) return document.createElement(from.tagName);
  const chip = from.getAttribute("data-chip");
  if (from.tagName === "A") {
    const href = from.getAttribute("href") ?? "";
    if (!safeHref(href)) return null;
    const a = document.createElement("a");
    a.setAttribute("href", href);
    if (chip === "node") {
      a.setAttribute("data-chip", "node");
      a.setAttribute("contenteditable", "false");
    }
    return a;
  }
  const id = from.getAttribute("data-id");
  if (from.tagName === "SPAN" && chip === "person" && id) {
    const span = document.createElement("span");
    span.setAttribute("data-chip", "person");
    span.setAttribute("data-id", id);
    span.setAttribute("contenteditable", "false");
    return span;
  }
  return null;
}

function copy(from: Node, to: Node) {
  for (const child of from.childNodes) {
    if (child instanceof Text || child.nodeType === Node.TEXT_NODE) {
      to.appendChild(document.createTextNode(child.textContent ?? ""));
    } else if (child.nodeType === Node.ELEMENT_NODE) {
      const el = child as Element;
      if (el.namespaceURI !== "http://www.w3.org/1999/xhtml") continue;
      if (DROPPED.has(el.tagName)) continue;
      const made = shell(el);
      if (made) to.appendChild(made);
      copy(el, made ?? to);
    }
  }
}

// Puts a line's HTML into an element as the marks, links and chips the
// editor makes and nothing else, whoever wrote the line. Every line
// reaches the screen through here.
export function drawLine(into: HTMLElement, html: string) {
  const made = document.createDocumentFragment();
  copy(parse(html), made);
  into.replaceChildren(made);
}

export const textOf = (html: string) => parse(html).textContent ?? "";
