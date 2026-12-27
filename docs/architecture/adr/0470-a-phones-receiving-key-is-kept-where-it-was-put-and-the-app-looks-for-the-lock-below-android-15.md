# ADR 0470: A phone's receiving key is kept where it was put, and the app looks for the lock below Android 15

> Status: accepted
> Date: 2026-12-28

## Context

- ADR-0461 decision 7 puts a receiving key in the Android Keystore from
  Android 13 and lets it serve only while the phone is unlocked.
- A phone is updated after its keys were made, and the version of
  Android does not say that its Keystore does X25519.
- A key that requires an unlocked device has known faults on Android 12
  to 14, where a face that is not strong enough unlocks the phone and
  leaves the key locked.

## Decision

1. The app asks the Keystore to make the key and agrees with it once.
   Where either fails, the key is made by the app and stored sealed.
2. A key is looked for in the Keystore and then among the sealed files,
   whatever the version of Android.
3. A receiving key or the key that seals it requires an unlocked device
   from Android 15. Below it the app reads whether the device is locked
   before it uses either.

## Alternatives

- **Choose the place by the version at each use.** A phone that is
  updated loses its keys.
- **Require an unlocked device on every version.** A person who unlocks
  with their face on Android 12 to 14 cannot read.

## Consequences

- Below Android 15 the app's own check, and not the Keystore, holds a
  receiving key back while the phone is locked.

## Signs the decision was wrong

- A receiving key is used on a locked phone below Android 15.
