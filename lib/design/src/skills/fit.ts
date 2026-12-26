// Which skills suit the person's bots, from each bot's role and
// introduction alone (ADR-0431 decision 13). Nothing else is read and
// nothing is sent.

// How many skills are offered.
const MOST = 3;
// Fewer shared pairs of letters than this say nothing.
const LEAST = 2;

// The pairs of letters that stand side by side in a word.
function pairs(text: string): Set<string> {
  const found = new Set<string>();
  for (const word of text.toLowerCase().split(/[^\p{L}\p{N}]+/u)) {
    const letters = Array.from(word);
    for (let at = 1; at < letters.length; at++)
      found.add(letters[at - 1] + letters[at]);
  }
  return found;
}

export function fit<
  B extends { about: string },
  S extends { name: string; summary: string },
>(bots: B[], skills: S[], most = MOST): { skill: S; bot: B }[] {
  const read = bots.map((bot) => ({ bot, of: pairs(bot.about) }));
  return skills
    .flatMap((skill) => {
      const words = [...pairs(`${skill.name} ${skill.summary}`)];
      let best: { bot: B; score: number } | undefined;
      for (const { bot, of } of read) {
        const score = words.filter((pair) => of.has(pair)).length;
        if (score >= LEAST && score > (best?.score ?? 0)) best = { bot, score };
      }
      return best ? [{ skill, ...best }] : [];
    })
    .sort((a, b) => b.score - a.score)
    .slice(0, most)
    .map(({ skill, bot }) => ({ skill, bot }));
}
