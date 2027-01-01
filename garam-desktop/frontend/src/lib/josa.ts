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
  const end = ending(name);
  if (end === undefined) return unknown;
  return end === "open" ? open : closed;
}

// The names garam itself puts into a sentence, as Korean reads them:
// how one written in letters ends cannot be told from its letters.
const READ: Record<string, string> = {
  Claude: "클로드",
  "Claude Code": "클로드 코드",
  Codex: "코덱스",
  opencode: "오픈코드",
  "Google Antigravity": "구글 안티그래비티",
  pi: "파이",
  GitHub: "깃허브",
  Notion: "노션",
  Slack: "슬랙",
};

// Whether a name ends in a vowel, in ㄹ, which takes 로 as a vowel does,
// or in another consonant; undefined where its sound is not known.
function ending(name: string): "open" | "rieul" | "closed" | undefined {
  const said = name.trim();
  const last = (READ[said] ?? said).slice(-1);
  const syllable = last.charCodeAt(0) - 0xac00;
  if (syllable >= 0 && syllable <= 11171) {
    const final = syllable % 28;
    return final === 0 ? "open" : final === 8 ? "rieul" : "closed";
  }
  if (!/\d/.test(last)) return undefined;
  if ("178".includes(last)) return "rieul";
  return "036".includes(last) ? "closed" : "open";
}

// The pairs a message writes after a {value} where either may be right.
const PAIRS: Record<string, (name: string) => string> = {
  "이(가)": subjectParticle,
  "을(를)": objectParticle,
  "은(는)": topicParticle,
  "과(와)": (name) => particle(name, "과", "와", "과(와)"),
  "와(과)": (name) => particle(name, "과", "와", "와(과)"),
  "(으)로": (name) => {
    const end = ending(name);
    if (end === undefined) return "(으)로";
    return end === "closed" ? "으로" : "로";
  },
};

const SLOT =
  /\{(\w+)\}(이\(가\)|을\(를\)|은\(는\)|과\(와\)|와\(과\)|\(으\)로)?/g;

// fill is text with each {name} in it filled from values, and the
// particle after one chosen for what filled it.
export function fill(
  text: string,
  values: Record<string, string | number>,
): string {
  return text.replace(SLOT, (whole, name: string, pair?: string) => {
    if (!(name in values)) return whole;
    const value = String(values[name]);
    return value + (pair ? PAIRS[pair](value) : "");
  });
}
