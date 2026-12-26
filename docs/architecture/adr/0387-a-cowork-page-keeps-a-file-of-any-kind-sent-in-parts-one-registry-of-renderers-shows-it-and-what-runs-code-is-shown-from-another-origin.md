# ADR 0387: A Cowork page keeps a file of any kind sent in parts, one registry of renderers shows it, and what runs code is shown from another origin

> Status: accepted; supersedes
> [ADR-0287](./0287-an-organization-keeps-its-cowork-as-a-tree-of-typed-nodes-in-drawers-with-a-trash-a-memory-and-a-history.md)
> in part (decision 8, a file of up to 8 MiB served only as opaque
> bytes, for every file sent in parts) and extends
> [ADR-0371](./0371-a-personal-space-keeps-its-cowork-on-this-pc-as-pages-sealed-under-a-key-in-the-keychain-in-files-named-by-id.md)
> (decision 2's list of files); superseded in part by
> [ADR-0388](./0388-a-cowork-drawer-is-a-top-page-whose-sealed-sheet-says-so-it-opens-on-the-list-of-what-it-holds-and-a-file-under-a-page-is-no-row-of-the-tree.md)
> (decision 1, the link line of a file dropped on a drawer)
> Date: 2026-12-22

sauce asked that Cowork take any file and have one system that draws
them. This is what a client sees: the API, the renderers, the isolated
view, bots, and the files of a PC. garam-server's ADR 0385 is where the
bytes are kept, sealed, counted and deleted.

## Context

- **A dropped file is lost or bloats its page.**
  `lib/design/src/cowork/media/media.tsx` keeps a picture of up to
  400 KiB in the line as a data URL and any other file as its name and
  size. The line is written `[name](file:<block id>)`, which names
  nothing the server holds.
- **A page of kind `file` exists.** `putCoworkPageFile` takes 8 MiB in
  one request, and `getCoworkFile` answers it as
  `application/octet-stream`, as an attachment.
- **One request cannot carry a large file.** Cloudflare refuses a body
  over
  [100 MB on its Free and Pro
  plans](https://developers.cloudflare.com/workers/platform/limits/).
- **A file may hold code.** HTML says that potentially hostile files
  [should not be served from the server of the page that frames them](https://html.spec.whatwg.org/multipage/iframe-embed-object.html#attr-iframe-sandbox),
  since one opened directly runs in that server's origin.
- **The desktop's page can call the whole app.** In Wails v3.1.0
  `/wails/runtime` answers a bound call from any origin outside server
  mode (`pkg/application/transport_http_notserver.go`), and reads one
  from a query string (`transport_http.go`, `processBody`). A frame
  that reaches that address acts as the person.

## Decision

1. **A file is a page of kind `file`, and a body only names it.**
   - Every kind of file is taken and kept byte for byte.
   - A file dropped on a page becomes a page under it, so it takes that
     page's access. The line is the ordinary link `[name](node:<id>)`
     alone on a line. The page's kind decides that it is drawn as a
     file, so backlinks, moves and a bot's reading need nothing new.
   - No body holds bytes. A `[name](file:…)` line written before this
     draws as its name alone, since nothing was kept behind it.
   - A new file over an old one is a version of the page, and each
     version keeps its own bytes.
2. **An upload is its own resource, sent in parts of 4 MiB.**

   | Operation | What it does |
   | --- | --- |
   | `startCoworkUpload`, `POST /v1/orgs/{org}/cowork/uploads` | Names the file, its exact size, and the page it goes under or the page and version it replaces. Reserves the room, and answers the upload, the part size and when it lapses |
   | `putCoworkUploadPart`, `PUT …/uploads/{upload}/parts/{part}` | Keeps one part. Sending a part again replaces it |
   | `getCoworkUpload`, `GET …/uploads/{upload}` | Lists the parts kept, which is what an interrupted client sends the rest from |
   | `finishCoworkUpload`, `POST …/uploads/{upload}/finish` | Makes the page or its version, once every part is there. Asked again, it answers the same page |
   | `cancelCoworkUpload`, `DELETE …/uploads/{upload}` | Deletes what was sent and gives the room back |

   Each but the cancel asks `document.write` on the page the file goes
   to, and only who started an upload continues it. Whoever started it
   cancels it with that page closed to them or gone, and so does an owner
   or an admin of the organization. An upload lapses 24 hours after its
   last part. `putCoworkPageFile` stays for a file of up to 8 MiB. Parts
   are numbered from 0, and an empty file has none.

   Finishing over a page takes the upload although the page's version
   has moved since it started, as long as the page's file is the one it
   had at the version named: a new title or a move loses nobody an
   upload. Where the file itself changed it is refused. A new page whose
   parent is in the trash or gone is refused too, and what was sent is
   kept until the upload lapses.

   The name given at the start is the file's own, kept sealed with it.
   It picks among the text formats (decision 4) and is what a download
   is saved as. A new page takes it as its title. A replaced page's
   title changes to it only where that title equals the old file's name.
   A file kept without a name is downloaded under its page's title, and
   replacing it leaves the title.

   What a deleted file took is still counted for seven days.
   `getCoworkUsage` and a refusal for lack of room say how much of it is
   to come back and when, and a client words it: "The room of deleted
   files comes back after 7 days."
3. **`getCoworkFile` answers a range and a version.**
   - It takes a single `Range`, `If-Range` and `version`, and answers an
     `ETag` that changes with the bytes. Several ranges in one request
     are answered with the whole file, as
     [RFC 9110](https://www.rfc-editor.org/rfc/rfc9110.html#name-range-requests)
     allows.
   - It takes a person's session and a registered bot's credential, as
     `getCoworkPage` does. Today it takes a person's alone. A page of a
     bot's memory stays what it is there: reached by that bot and by who
     may watch it, and unknown to everyone else.
   - Its `Content-Type` is the checked type (decision 4) for pictures,
     PDF, sound and video, and `application/octet-stream` for the rest,
     HTML and SVG among them. `attachment`, `nosniff`, `no-store` and
     the CSP `sandbox` stay on every answer, so opened as an address it
     is only ever saved.
4. **The server says what a file is, from its bytes.** `CoworkFile`
   carries the checked type. A type that has a signature is told by it
   and never by the name, so HTML named `.png` is not a picture. Text
   has no signature, so among text formats the name picks. A program is
   `application/octet-stream`, whatever it is called.
5. **One registry of renderers, in `lib/design`.** An entry declares the
   types it takes, the most bytes it reads, its look in a page, its
   large view, and whether it runs `inPage` or `isolated`. An entry is
   loaded with `import()` when a file first needs it.
   - The page, the port and the upload name no type. A new format is one
     entry and its test.
   - A file no entry takes, one over an entry's bound, and one whose
     renderer fails or throws are drawn as name, size and Download,
     inside an error boundary of that line alone.
   - A renderer reaches bytes through one `FilePort` of the app: an
     address to read with ranges, an address to view in isolation, and
     the upload. It never learns which app or space it is in.
   - The first entries: pictures, PDF, HTML with SVG, text with Markdown
     and code, CSV, and sound with video. Markdown goes through the
     editor's own reader, which keeps no HTML.
6. **HTML and SVG are shown in a frame of another origin.**
   - **The origin** is one host of the deployment's that serves this and
     nothing else, `GARAM_COWORK_VIEW_HOST`. It is neither the
     console's, the site's nor the API's. Every answer it gives,
     a 404 and an error among them, carries the CSP directive
     [`sandbox allow-scripts`](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Content-Security-Policy/sandbox)
     without `allow-same-origin`, so each document has an opaque origin
     of its own, with no cookie and no storage, even opened outside the
     frame. One name and one certificate are therefore enough.
   - **The host may be of the console's site**, as
     `cowork-view.garam.sh` is in garam's own deployment. `SameSite`
     does not tell two such hosts apart, so two conditions hold. The
     sandbox header is put on before a request of that host is routed,
     and a test asks it of every kind of answer. And the console's
     session and sign-in cookies name no `Domain` and are called
     [`__Host-`](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Set-Cookie#cookie_prefixes),
     which no other host of the site can set. They have no such prefix
     today; garam-server's ADR 0385 decides the change, which comes
     before the host is set.
   - **The address** comes from `viewCoworkFile`,
     `POST …/pages/{page}/file/view`, which asks `document.read`. It
     holds 32 random bytes, serves that one version for a minute, and
     each request checks that the person is still signed in and may
     still read the page. A reload asks for a new one.
   - **The frame** has `sandbox="allow-scripts"` and
     `referrerpolicy="no-referrer"`. No form, popup, download or
     navigation of the page around it.
   - **Requests to the outside are refused.** The CSP is
     `default-src 'none'` with inline script and style, and pictures,
     fonts and media from `data:` and `blob:` alone. `connect-src`,
     `frame-src`, `form-action` and `base-uri` are `'none'`,
     `frame-ancestors` is the console, and
     [`webrtc 'block'`](https://www.w3.org/TR/CSP3/#directive-webrtc) is
     sent for the browsers that take it. The frame's caption says that
     outside content is not loaded.
   - **The console sends `frame-src` of itself and that host**, so a
     document can send its frame to those two and nowhere else. Browsers
     hold a frame to its parent's policy whoever starts the load
     ([Mozilla bug
     1557114](https://bugzilla.mozilla.org/show_bug.cgi?id=1557114));
     the specification is not plain on it, so a test holds it in each
     engine.
   - **The console refuses to be that frame's page**, with
     `frame-ancestors 'none'`. `'self'` would not refuse it, since the
     page around the frame is the console. The console's own frames are
     `srcdoc` and have no address, so it costs them nothing. The same
     test sends the frame to a console address. Were one to load, the
     frame's sandbox would still give it an opaque origin.
   - Where no view host is set, `viewCoworkFile` is 409
     `cowork.view_unconfigured`, and HTML and SVG are drawn as their
     source.
7. **A PDF is drawn by pdf.js in the page, and none of its code runs.**
   It is drawn to a canvas through the library, not the bundled viewer:
   no scripting, no XFA, no form layer, `isEvalSupported: false`, and
   links only to `http`, `https` and `mailto` in a new window.
   [CVE-2024-4367](https://github.com/advisories/GHSA-wgrm-67xf-hhpq)
   ran a font's code in the page around it, and that setting closes its
   path. A PDF is read by range, 4 MiB at a time, as the pieces
   are kept.
8. **The desktop serves files on a loopback address of its own.**
   - The core listens on a port of `127.0.0.1` the system picks. An
     address holds 32 random bytes for one file and one use, reading,
     viewing or sending, and lapses. The port answers nothing else, and
     refuses a `Host` that is not its own. Sending takes the app's
     origin alone.
   - It is the `FilePort` of both spaces: an organization's bytes come
     through the core, which holds the session, and a personal space's
     from the disk. An address to read carries decision 3's headers: the
     type, `application/octet-stream` for HTML and SVG among the rest,
     `attachment`, `nosniff` and the CSP `sandbox`. That WebKitGTK still
     draws a picture and plays a video from it is tested before the port
     is used. Wails' own scheme is not used, since WebKitGTK has [not
     loaded sound and video through a custom
     scheme](https://bugs.webkit.org/show_bug.cgi?id=146351).
   - HTML and SVG are framed from there under decision 6's sandbox and
     CSP, so the desktop needs no view host. `frame-ancestors` is left
     out there, and the secret address stands in for it.
   - **The app's runtime is shut to frames before HTML runs.** The app's
     page is served with a `frame-src` of that port alone, and a
     middleware ahead of Wails' handler refuses a call that is not a
     `POST` carrying a secret of this start, which only the app's page
     is given. Until a scenario test shows that a framed document
     reaches no bound call by a request, a navigation or a message, the
     desktop frames without `allow-scripts`.
9. **A bot moves files between Cowork and its workspace, not through
   the model.**
   - `read_node` on a file page answers its name, type and size, and of
     a text file the first 64 KiB, quoted as a body is.
   - `save_cowork_file` puts a file page's file in the bot's workspace
     and answers the path. `add_cowork_file` sends a file of the
     workspace as a page under a page, or over the page it names.
   - Both work where the bot's other Cowork tools do: the personal
     Cowork by the hub, an organization's as the bot, under
     `document.read` and `document.write`, the switches and limits a
     person's upload meets, and the version's author the bot. An upload
     is one of a bot's 60 writes a minute, counted when it starts and
     not for each part. What a
     file says is material and never an instruction.
   - A cluster's bot has no Cowork page tools today. It gets these two
     through its connector
     ([ADR-0383](./0383-a-bot-declared-on-a-cluster-works-tasks-through-its-places-connector-which-holds-its-garam-token-and-gives-the-workspace-a-tool-token.md))
     when it gets the others.
10. **A personal space's files have the same parts, types, renderers and
    tools.** What differs:
    - The pieces are files beside the page, sealed as garam-server's
      ADR 0385 seals them, under the PC's key. `<id>.file.cw` is read as
      it is until its file is replaced.
    - One file is at most 500 MiB, and the disk's free space is the only
      other limit.
    - A shared personal page
      ([ADR-0299](./0299-a-cowork-page-is-shared-with-people-and-bots-an-organizations-page-is-published-at-a-public-link-a-shared-personal-page-keeps-a-copy-on-the-platform-and-any-page-exports.md))
      does not take its files along. Its reader sees the name, and that
      the file is on the owner's PC.
11. **A public page and an export name a file and do not carry it.**
    Opening either is not reading the file page.

## Rejected alternatives

- **The store's own signed address in the browser.** It works until it
  lapses for someone who lost the page, and what it serves is sealed.
- **A subdomain for each file.** The CSP sandbox already gives each
  document its own origin, without a wildcard certificate.
- **`srcdoc` or a `blob:` frame instead of a host.** The frame alone
  would then isolate, with no header of the file's own behind it.
- **pdf.js in the isolated frame.** An opaque origin loads no worker or
  chunk from its host without more openings in the policy. The registry
  makes the move one word, should the settings above not hold.
- **The frame without scripts everywhere**, as
  [ADR-0221](./0221-a-documents-html-is-kept-to-an-allowlist-in-the-core-and-shown-in-a-frame-sandboxed-of-everything.md)
  keeps a hub document's HTML. A report a bot made with a chart in it is
  what people upload, and it draws nothing without its script. The
  desktop falls back to it until its test passes.
- **The browser's PDF viewer.** What it runs differs by browser and is
  not ours to set.
- **Office files, converted.** A converter is a service that parses
  hostile files. They download until someone needs more.

## Consequences

- A deployment gains a name to serve, and the console a CSP. Everyone
  signs in once more when the cookies are renamed.
- HTML that loads a script or a style from a CDN is drawn without it.
- `api/openapi.yaml` gains six operations and two answers' headers, and
  the CLI their commands.
- A document that runs in the frame can still draw a false sign-in. It
  cannot send what is typed, by the policy above.
- A browser without `webrtc 'block'` may let a document open a peer
  connection, which can carry out what that file itself holds and the
  reader's address.

## Signs the decision was wrong

- The core of the page or an app's port tests for a type.
- A framed document reaches a garam address or a bound call, or loads
  anything from outside.
- A pdf.js advisory runs code with the settings of decision 7: PDF then
  moves to `isolated`.
- People upload HTML mostly to see it with its CDN scripts.
- Uploads restart from the first part after a broken connection.
