# ADR 0226: A person signs in to garam.sh with GitHub through an OAuth App, under subjects only it asserts

> Status: accepted
> Date: 2026-12-11

Drafted for #2481, which reserves no number: 0226 is the next free one
on `dev` and in the open pull requests, after ADR-0225 of the same
issue.

## Context

- **What the owner decided.** garam.sh's sign-in is email, Google and
  GitHub
  ([discussion 9](https://github.com/garamsh/discussions/discussions/9),
  "비용·결제·로그인·호스팅", item 3), and a person makes an account and
  an organization there (the same discussion, "garam 첫 판 범위",
  item 1).
- **What is built.** A `Provider` runs the authorization-code flow
  with PKCE, and Google's is the one implementation, over OIDC
  ([sign-in.md](../sign-in.md)). A sign-in through a provider creates
  the user the first time, with the provider's subject as the user's
  GRN identifier, and creating an organization is open to any
  signed-in user, who becomes its owner. The local password accounts
  keep the `local-` prefix, which no provider may assert (ADR-0041).
- **What GitHub offers.** GitHub is not an OIDC issuer: an OAuth App's
  code, with a PKCE verifier, is exchanged for an access token, and
  `GET /user` answers the account's numeric `id`, its `login` and its
  `name`. A token issued with no scope reads the public profile.

## Decision

1. **GitHub is a second `Provider`, `github`,** in
   `platform/internal/authn/github.go`. It sends the S256 challenge,
   exchanges the code with the verifier, reads `GET /user` with the
   token, and keeps the token nowhere. It asks for no scope. The
   nickname is the account's name, else its login.
2. **Its subject is `github-` and GitHub's numeric user ID.** The ID
   never changes where a login can be renamed, and Google's subjects
   are numeric too, so the prefix keeps the two apart in the one user
   identifier space. No other provider may assert a subject under
   `github-`, as none may under `local-`: the callback refuses it.
3. **It is configured as Google is:** `GITHUB_CLIENT_ID` and
   `GITHUB_CLIENT_SECRET` together or neither, with
   `GITHUB_REDIRECT_URL`; unset, the provider is not registered and
   `GET /auth/providers` does not list it. The chart's `api.github`
   takes the secret by reference and refuses a partial set. The site
   shows its button only where the backend lists it.
4. **An account made this way belongs to no organization** until its
   holder creates one, which any signed-in user may, or accepts an
   invitation. Organizations still grow by invitation (ADR-0006); what
   opens is the account.

Email sign-up, the third way the owner named, needs a mail sender garam
does not have, and is decided in #2510.

## Consequences

- garamsh registers an OAuth App for garam.sh whose callback is the
  site's `/api/auth/callback/github`, and the deployment holds its
  secret. That is the owner's to do (`verify-on-pc`).
- A person with both a Google and a GitHub account gets two garam
  accounts; nothing links them.
- A GitHub account whose ID is reused by GitHub would be the same
  garam account, which GitHub does not do.

## Signs the decision was wrong

- People expect their Google and GitHub sign-ins to reach one account.
- A later need, such as reading the person's repositories at sign-in,
  asks for a scope, which this sign-in must then justify per person.
