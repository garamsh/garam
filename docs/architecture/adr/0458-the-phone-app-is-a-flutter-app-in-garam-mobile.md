# ADR 0458: The phone app is a Flutter app in garam-mobile

> Status: accepted
> Date: 2026-12-27

## Context

- ADR-0447 and ADR-0457 give the owner a phone app and leave what it is
  built with.
- Flutter, React Native and Capacitor each built the same short trial:
  a long streaming chat in Korean, the keyboard, selection, and a reply
  from the lock screen.
- Medians of five runs of release builds on an Android 16 emulator,
  to be compared with each other only:

  | | Flutter | React Native | Capacitor |
  |---|---|---|---|
  | Cold start, window / chat shown, ms | 639 / 594 | 214 / 474 | 428 / 778 |
  | Late frames in a fast scroll, % | 0.5 | 0.2 | 0.4 |
  | Press to first frame, ms | 50 | 63 | 94 |
  | Memory (PSS), MB | 79 | 138 | 237 |
  | APK, arm64, MB | 20.3 | 34.4 | 3.5 |

- Korean composition worked in all three, on the emulator and, for
  Flutter, in an iPhone simulator.

## Decision

1. **The phone app is written in Flutter**, one code base for iPhone
   and Android. It draws its own screens and takes colours from
   `lib/design`'s stylesheet by generating them.
2. **It is `garam-mobile/`**, a unit of its own.
3. **Its code is in folders by subject**: a folder for each screen's
   subject, `app` for the frame around them, `host` for what it reads
   of a PC and `design` for what it draws with. A file one subject uses
   sits in that subject's folder.
4. **The oldest systems are iOS 17 and Android 11 (API 30).** iOS 17 is
   the first whose CryptoKit holds the HPKE that devices seal with
   (ADR-0447). Android 11 is the first whose Keystore lets a key ask for
   the screen lock or a biometric at each use.
5. **It is `sh.garam.mobile` on both stores**, under the `sh.garam`
   prefix that the desktop app's `sh.garam.desktop` carries. A store
   keeps an identifier for good, so this one does not change. The
   name a person reads is `garam` everywhere, with nothing after it.
6. **A package from outside is one that is widely used and
   maintained**, under a licence that lets the app be distributed, at an
   exact version with its hash in `pubspec.lock`.
7. **Made-up data is outside `lib/`**, in `demo/`, so no release holds
   it, and a test and a check of the built release say so.

## Alternatives

- **React Native.** Its first content showed about 0.12 s sooner and it
  could have shared TypeScript. It used more memory and answered a press
  later, a code block could not be selected with the text around it, and
  the trial's list had to be rebuilt to show at all.
- **Capacitor.** It could have shared the web screens. The text box left
  the keyboard behind, a reply from the lock screen had to be written a
  second time in Java, and it was slowest to show and largest in memory.

## Consequences

- The app shares no screen and no TypeScript with the desktop app and
  the web console. A shared screen is drawn a second time in Dart, and
  the sealed format is implemented again, held by common test vectors.
- The notification extension on iOS is Swift in any of the three.
- Building for iPhone needs a macOS runner.

## Signs the decision was wrong

- Korean input or text selection fails on a real phone and cannot be
  mended in the app.
- A screen's rule changes on the desktop and the phone keeps the old
  one, again and again.
