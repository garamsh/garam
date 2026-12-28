// The object particle after a name: 을 where its last syllable or digit
// ends in a consonant, 를 where it ends in a vowel, and both for a name
// written in letters whose sound is not known.
export function objectParticle(name: string): string {
  return particle(name, "을", "를", "을(를)");
}

// The subject particle after a name: 이 or 가 by the same rule.
export function subjectParticle(name: string): string {
  return particle(name, "이", "가", "이(가)");
}

// The topic particle after a name: 은 or 는 by the same rule.
export function topicParticle(name: string): string {
  return particle(name, "은", "는", "은(는)");
}

function particle(
  name: string,
  closed: string,
  open: string,
  unknown: string,
): string {
  const last = name.trim().slice(-1);
  const syllable = last.charCodeAt(0) - 0xac00;
  if (syllable >= 0 && syllable <= 11171) return syllable % 28 ? closed : open;
  if (/\d/.test(last)) return "013678".includes(last) ? closed : open;
  return unknown;
}
