// The particles Korean puts after a name, by whether its last syllable
// ends in a consonant. A name not written in Hangul takes both forms.
const pick = (name: string, closed: string, open: string, both: string) => {
  const at = name.charCodeAt(name.length - 1) - 0xac00;
  if (at < 0 || at > 11171 || Number.isNaN(at)) return both;
  return at % 28 ? closed : open;
};

// The particle of the one a sentence is about.
export const topicParticle = (name: string) => pick(name, "은", "는", "은(는)");

// What a sentence about `name` may put after it. A language without
// particles leaves them out of its words.
export const particles = (name: string) => ({
  ga: pick(name, "이", "가", "이(가)"),
  eul: pick(name, "을", "를", "을(를)"),
  wa: pick(name, "과", "와", "와(과)"),
});
