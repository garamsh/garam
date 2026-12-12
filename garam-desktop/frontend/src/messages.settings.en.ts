// The words of the Settings screens that sit beyond the first ones, in
// English. Merged into `en` in messages.en.ts.
export const settingsEn = {
  "secrets.title": "Secrets",
  "secrets.new": "New secret",
  "secrets.kept": "Values stay in your computer’s keyring and are never shown again.",
  "secrets.unreadable": "Couldn’t read the secrets: {reason}",
  "secrets.none": "No secrets yet.",
  "secrets.noKeyring":
    "This computer has no keyring to keep a secret in. Install and start a Secret Service keyring, such as GNOME Keyring, then try again.",
  "secrets.locked":
    "The keyring is locked. Unlock it when your computer asks, then try again.",
  "secrets.refused": "The keyring refused: {detail}",
  "secrets.sites": "Allowed sites",
  "secrets.addFailed": "Couldn’t add the secret: {reason}",
  "secrets.name": "Name",
  "secrets.value": "Value",
  "secrets.cancel": "Cancel",
  "secrets.adding": "Adding…",
  "secrets.add": "Add secret",
  "secrets.changeFailed": "Couldn’t change the sites: {reason}",
  "secrets.removeFailed": "Couldn’t remove the secret: {reason}",
  "secrets.changeSites": "Change allowed sites",
  "secrets.save": "Save",
  "secrets.givenTo": "Bots given it",
  "secrets.notProtected": "Not protected",
  "secrets.removeAsk": "Remove {name}?",
  "secrets.removeWarn":
    "Remove {name}? Every bot loses it, and its value leaves the keyring.",
  "secrets.keep": "Keep it",
  "secrets.removeNamed": "Remove {name}",
  "secrets.editSites": "Edit sites",
  "secrets.remove": "Remove",
} as const;
