# Rules for editing this repository

Every spec here is public. Changing one is a promise to every party that follows it.

- English Markdown, plain and short. No code but a Go module that embeds a spec's test vectors, so that tests in Go can take them at a pinned version, and no CI beyond the YAML lint and that module's build.
- Normative words: MUST, MUST NOT, REQUIRED, SHALL, SHALL NOT, SHOULD, SHOULD NOT, RECOMMENDED, NOT RECOMMENDED, MAY and OPTIONAL mean what BCP 14 ([RFC 2119](https://www.rfc-editor.org/rfc/rfc2119), [RFC 8174](https://www.rfc-editor.org/rfc/rfc8174)) says, and only when they are in capitals. Do not use them in lower case to mean something weaker.
- Cite primary sources: the RFC, the Internet-Draft or the specification itself, not a blog post about it. Give the exact name and status. For an Internet-Draft, give its revision, its working group or individual status and its date, and say that it may change. Put each source in the spec's `references.md` with URL, title, status and the date you checked it. When you edit, check the status again.
- Do not include product-internal details. That means no internal ADR numbers, repository paths, session names, private hosts or past internal decisions. A product may appear only as an example, or in a "Known implementations" note.
- Write down behaviour that is decided. If something is still open, put it under "Open questions" in the spec's README. Do not write it into the normative text.
- Keep each spec's files consistent with each other: a requirement in `spec.md` has a matching statement in `conformance.md`, and every source cited has an entry in `references.md`.
- Conformance IDs are stable. Do not renumber or reuse them. A statement that changes meaning gets a new ID.
- Add every change to the spec's `CHANGELOG.md`. Follow the version rules in [README.md](README.md#versions).
- Do not tag. The lead tags after merge.
- Run `yamllint -s .` before you push.
