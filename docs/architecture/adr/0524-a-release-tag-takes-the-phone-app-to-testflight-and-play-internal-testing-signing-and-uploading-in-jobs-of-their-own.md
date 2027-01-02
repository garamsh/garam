# ADR 0524: A release tag takes the phone app to TestFlight and Play internal testing, signing and uploading in jobs of their own

> Status: accepted, not built: the workflow has not run, for the stores'
> credentials are not set
> Date: 2027-01-02

## Context

The phone app was signed by a workflow started by hand and handed to
nobody (`.github/workflows/mobile-testing.yml`). The owner decided
(2027-01-02) that a new release goes to TestFlight and to Google Play's
internal testing by itself.

The repository is public, so its logs and artifacts are read by any
signed-in account. An App Store Connect team key reaches every app of
the team: ["Team API keys are applied across all apps, so app access
can't be limited for an API
key."](https://developer.apple.com/help/app-store-connect/get-started/app-store-connect-api)
A job that runs the app's build also runs the build code of every Dart,
Gradle and Swift dependency.

## Decision

1. **A release tag of garam uploads, and nothing else does.** The
   workflow `mobile-store.yml` starts on a pushed `vH.M.L`,
   `vH.M.L-dev.N` or `vH.M.L-rc.N`, which the tag rules let an
   administrator alone make. It has no other trigger. It reads that the
   whole set passed on the commit, as `release.yml` does.
2. **Internal testing is the only destination.** Play's track is
   `internal`, written in the workflow, and no input or variable changes
   it. The Apple upload names no group: App Store Connect gives the
   build to an internal group set up there. Nothing in the repository
   names an external group or another track, submits for review or
   publishes.
3. **Signing and uploading are separate jobs in separate environments.**
   - `mobile-testing` signs, with the secrets the test build already
     uses. Its deployment rule takes `v*` tags beside `dev`.
   - `mobile-store` uploads, and takes `v*` tags alone. It holds the
     upload credentials and builds nothing.
4. **The signed app passes between them locked** (`tool/lock.sh`) to a
   certificate made for this alone, kept as an artifact for one day. The
   upload job holds its private key, and takes only a file with the
   SHA-256 the signing job said (`tool/unlock.sh`).
5. **Apple is reached with a team key of the Developer role**, the
   narrowest that [uploads a
   build](https://developer.apple.com/help/app-store-connect/manage-builds/upload-builds),
   used for nothing else. The notarization key is another one. The
   upload is `xcrun altool`, Apple's own tool, on a Mac.
6. **Google is reached with no key.** Workload Identity Federation gives
   the upload job, alone granted `id-token: write`, the identity of a
   service account in the project `garam-sh`. The provider takes a token
   only of this repository, the environment `mobile-store` and a release
   tag. In Play Console the account has
   ["Release apps to testing tracks"](https://support.google.com/googleplay/android-developer/answer/9844686)
   on the app `sh.garam.mobile` alone.
7. **The Play upload is a published action** pinned by commit,
   `r0adkll/upload-google-play`, which reads the federated credential
   through Google's library. While the app is a draft in Play Console
   the release is uploaded as a draft and a person rolls it out there;
   the variable `GARAM_PLAY_APP_IS_DRAFT` says so, and takes no other
   meaning.
8. **Each store has its switch**, the repository variable
   `GARAM_STORE_IOS` or `GARAM_STORE_ANDROID`. Without `on` its jobs do
   not run, and neither store waits for the other. Android stays off
   until the first bundle has been uploaded by hand, which the
   [API requires](https://developers.google.com/android-publisher/edits).
9. **The build holds remote use** (ADR-0488), as the test build does,
   and both stores take one build number, the minutes since 2026 began.

## Consequences

- A release reaches the testers with nobody touching a console, once the
  app in Play Console is no longer a draft.
- A `-dev.N` release reaches them too. Every release garam has cut so
  far is one, and internal testers are the team.
- The signing secrets become readable by a job on a `v*` tag, which an
  administrator alone makes.
- An upload job that fails is run again only while the day-old artifact
  is there; later the whole workflow is run again, which builds under a
  new number.
- What only a first run shows is not yet known: that App Store Connect
  gives an `altool` upload to the internal group by itself, and that it
  asks no export compliance answer of each build.

## Alternatives considered

- **One job that signs and uploads.** Nothing would pass between jobs,
  and every dependency's build code would run where the team's upload
  key is, with the right to ask for Google's token.
- **A tag of its own for the app.** It needs another tag rule and a
  person to push a second tag at each release.
- **gradle-play-publisher**, which knowno uses. It runs Gradle, and with
  it the app's build code, in the job that holds the credential.
- **fastlane.** A Ruby toolchain for two uploads that Apple's tool and
  one action do.
- **A Google service account key.** A secret that does not expire, where
  the platform offers a token that does.

## Signs the decision was wrong

- A build is handed to anyone outside the internal groups.
- Testers wait on a person after a release, on a setting the workflow
  could have carried.
