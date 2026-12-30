// The page never sends its own words as a message of the person. Who speaks is told by how loud it is (apart() in
// speech.js), and a speaker that somebody turns up in the middle of a sentence is louder than all that came back before.
// So what was written down is compared with what the page read out at that time.
import { secondsOf } from "./arriving.js";

const PIECE = 0.064; // seconds, see public/ear.worklet.js
export const LEAD = 9; // pieces: so late a sound can come back
const MOST = 24; // so many pieces are compared
const LOUD = 0.003; // what is quieter is no word
const SHORT = 0.3; // seconds: nobody says a word in less
// Measured on 30 December 2026 in a simulated room: of the page alone 95 of 100 recordings had more than 0.47 and all more than 0.37, of people 95 of 100 less than 0.25 and all less than 0.4.
const SAME = 0.45; // more is the page itself, whatever the listener wrote down
const MAYBE = 0.3; // and here the words have to agree
const LATE = 1; // so many seconds after it is played a sound can still be on its way through the speaker and the room
const ABOUT = 1.5; // nobody knows exactly at which word of a sentence the page is
const WORDS = 4; // people say fewer words also when the page has just said the same ones
const HEARD = 0.6; // so much of the letters of a word
const NEARLY = 0.7; // and so many of the words that stand together
const FAST = 5; // nobody says more words in a second
const SLOW = 2; // nor fewer

let read = []; // what this page has read out: { text, from, to, whole }

/** From now on this is heard. What it returns is called when it ends, with true when all of it was heard. */
export function readsNow(text, now = performance.now() / 1000) {
  const it = { text, from: now, to: Infinity, whole: false };
  read = [...read.filter((r) => r.to > now - 180), it]; // a recording is no longer than two minutes
  return (whole, at = performance.now() / 1000) => { if (it.to === Infinity) Object.assign(it, { to: at, whole }); };
}

const NUMBERS = /^(?:\d.*|zero|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|(?:thir|four|fif|six|seven|eigh|nine)teen|(?:twen|thir|for|fif|six|seven|eigh|nine)ty|hundred|thousand|million|point)$/;
const cut = globalThis.Intl?.Segmenter && new Intl.Segmenter(undefined, { granularity: "word" });
/** The words of a text, each with where it stands. A number is 0, for it can be written in many ways. */
function wordsOf(text) {
  const all = cut ? [...cut.segment(text)].filter((s) => s.isWordLike).map((s) => ({ at: s.index, to: s.index + s.segment.length }))
    : [...text.matchAll(/[\p{L}\p{N}\p{M}'’]+/gu)].map((m) => ({ at: m.index, to: m.index + m[0].length }));
  return all.map((w) => { const s = text.slice(w.at, w.to).toLowerCase().replace(/[^\p{L}\p{N}]/gu, ""); return { ...w, s: NUMBERS.test(s) ? "0" : s }; })
    .filter((w, i, l) => w.s && !(w.s === "0" && l[i - 1]?.s === "0"));
}

/** The words that the page read out between these two moments, in seconds. */
export function readBetween(from, to, all = read) {
  return all.filter((r) => r.from < to && r.to + LATE > from).flatMap((r) => {
    const long = r.whole ? r.to - r.from : Math.max(secondsOf(r.text), Math.min(r.to, to) - r.from);
    return wordsOf(r.text).filter(({ at, to: end }) => r.from + (at / r.text.length) * long < Math.min(to, r.to) + ABOUT && r.from + (end / r.text.length) * long > from - LATE - ABOUT);
  }).map((w) => w.s);
}

/** Where the words of both go together best, letter by letter: a listener writes two words as one, or another one that sounds like it. */
function together(heard, own) {
  const a = heard.join(""), b = own.join(""), width = b.length + 1;
  const score = new Int16Array((a.length + 1) * width);
  let top = 0;
  for (let i = 1; i <= a.length; i++) for (let j = 1; j <= b.length; j++) {
    const at = i * width + j;
    score[at] = Math.max(0, score[at - width - 1] + (a[i - 1] === b[j - 1] ? 1 : -1), score[at - 1] - 1, score[at - width] - 1);
    if (score[at] > score[top]) top = at;
  }
  const same = new Uint8Array(a.length);
  for (let at = top; score[at] > 0;) {
    const i = Math.floor(at / width), j = at % width;
    if (score[at] === score[at - width - 1] + (a[i - 1] === b[j - 1] ? 1 : -1)) { if (a[i - 1] === b[j - 1]) same[i - 1] = 1; at -= width + 1; } else at -= score[at] === score[at - 1] - 1 ? 1 : width;
  }
  let n = 0;
  return heard.map((w) => { const all = same.slice(n, n += w.length); return all.reduce((s, v) => s + v, 0) / w.length; });
}

/**
 * What is left of a text without what the page read out at that time, see itself(). sofar: more words may come. They are shown at once,
 * but for those of the page as long as nobody was heard while it was silent.
 */
export function withoutOwn(text, own, { same = 0, plays = 0, theirs = 0 } = {}, sofar = false) {
  const words = wordsOf(text), alone = theirs <= SHORT;
  if (alone && same > SAME) return "";
  if (!words.length || !own.length) return text;
  const share = together(words.map((w) => w.s), own), is = share.map((n) => n >= HEARD), some = is.filter(Boolean).length;
  if (sofar) return alone && (words.length < WORDS ? words.every((w) => own.includes(w.s)) : 2 * some >= words.length) ? "" : text;
  // Where a person speaks too, "Stop" after "your" is not the "shop" of the page: its first and last word have to be the same.
  const edge = theirs ? share.map((n) => n === 1) : is, from = edge.indexOf(true), to = edge.lastIndexOf(true) + 1;
  if (alone && same > MAYBE && 2 * some >= words.length) return "";
  if (to - from < WORDS || some < NEARLY * (to - from)) return text;
  // Who answers with the words of the question has said them: the page needs time for its words, and so does the person.
  if ((theirs && to - from > Math.ceil(plays * FAST)) || words.length - (to - from) < Math.ceil(theirs * SLOW)) return text;
  const left = [text.slice(0, words[from].at), text.slice(words[to]?.at ?? text.length)].join(" ").trim();
  return wordsOf(left).length ? left : "";
}

/** Every fourth moment of a sound. */
const fewer = (x) => Float32Array.from({ length: x.length >> 2 }, (_, i) => x[4 * i] + x[4 * i + 1] + x[4 * i + 2] + x[4 * i + 3]);

/**
 * What the last n pieces of a recording were. sounds: { piece, level, played } for them and for LEAD pieces before, played is what
 * the page played then, or null. same: how much that is the sound of the page, only a moment later, 1 when it is nothing else.
 * plays: for so many seconds it was. theirs: for so many seconds something was loud while the page was silent. sofar: only theirs.
 */
export function itself(sounds, n, sofar = false) {
  const lead = sounds.length - n, last = sounds.slice(lead), quiet = last.map((s) => s.level).sort((a, b) => a - b)[n >> 3] ?? 0;
  const loud = last.flatMap((s, i) => (s.level > Math.max(LOUD, quiet * 2.5) ? [i] : []));
  const could = loud.filter((i) => sounds.slice(Math.max(0, lead + i - LEAD), lead + i + 1).some((s) => s.played));
  const theirs = (loud.length - could.length) * PIECE, use = could.slice(0, MOST);
  if (sofar || !use.length) return { same: 0, plays: 0, theirs };
  const size = last[0].piece.length, mic = new Float32Array(n * size), own = new Float32Array((LEAD + n) * size);
  last.forEach((s, i) => mic.set(s.piece, i * size));
  for (let i = 0; i < LEAD + n; i++) { const s = sounds[lead - LEAD + i]; if (s?.played) own.set(s.played, i * size); }
  /** How much both are the same when the second one comes so much earlier: on the whole, and in each piece. */
  const compare = (a, b, long, late) => {
    let ab = 0, aa = 0, bb = 0;
    const each = use.map((p) => {
      let xy = 0, xx = 0, yy = 0;
      for (let i = p * long; i < (p + 1) * long; i++) { const x = a[i], y = b[i + LEAD * long - late]; xy += x * y; xx += x * x; yy += y * y; }
      ab += xy; aa += xx; bb += yy;
      return xy / Math.sqrt(xx * yy || 1);
    });
    return { late, each, whole: Math.abs(ab) / Math.sqrt(aa * bb || 1), mean: Math.abs(each.reduce((n, v) => n + v, 0)) / each.length };
  };
  const top = (all, by, n = 1) => all.sort((x, y) => y[by] - x[by]).slice(0, n);
  // First roughly, or a phone would need too long. A person who speaks louder than the page hides on the whole when it comes back, not in each piece.
  const a = fewer(mic), b = fewer(own), rough = Array.from({ length: (LEAD - 1) * size / 4 }, (_, late) => compare(a, b, size / 4, late));
  const near = [...top(rough, "whole", 4), ...top(rough, "mean", 4)];
  const all = [...near, ...new Set(near.flatMap(({ late }) => [-4, -3, -2, -1, 0, 1, 2, 3, 4].map((d) => Math.max(0, 4 * late + d))))].map((l) => (typeof l === "number" ? compare(mic, own, size, l) : l));
  const same = top(all, "whole")[0].whole, plays = top(all, "mean")[0].each.filter((v) => Math.abs(v) > SAME).length * PIECE;
  return { same, plays, theirs };
}
