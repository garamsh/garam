// A mention in a body, `[@name](person:<id>)`, by the rule the core
// reads it with.
const MENTION = /\[[^\]\n]*\]\(person:([^)\s]+)\)/g;

// Whom a body mentions, by ID.
export const mentionedIn = (body: string) =>
  [...body.matchAll(MENTION)].map((m) => m[1]);

// A body with each mention as the name read for its ID: the name the
// writer put there is not believed, which could be another person's.
export const named = (body: string, name: (id: string) => string) =>
  body.replace(MENTION, (_, id: string) => `@${name(id)}`);
