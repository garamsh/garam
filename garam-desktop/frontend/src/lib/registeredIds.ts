import type { Registration } from "../core/registeredBots";

// The GRNs an organization names this PC's bot by: a registered bot is
// one bot under the name it has here and under its registration's.
export function registeredIds(
  registrations: readonly Registration[],
  bot: string,
) {
  return registrations
    .filter((one) => one.state === "active" && one.bot === bot)
    .map((one) => `grn:${one.organization}/iam/bot/${one.slug}`);
}

// Reads an ID a task carries as the name this PC knows the bot by.
export function namedHere(registrations: readonly Registration[]) {
  const names = new Map(
    registrations.flatMap((one) =>
      registeredIds(registrations, one.bot).map((id) => [id, one.bot] as const),
    ),
  );
  return (id: string) => names.get(id) ?? id;
}
