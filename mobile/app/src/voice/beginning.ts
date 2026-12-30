const PIECE = 0.064; // seconds, in which it is measured how loud it is
const MOST = 5; // so many seconds before its first word was known a sentence began at the latest
const GAP = 0.5; // so long it is quiet before it. A shorter pause is a part of speaking
const BEFORE = 0.3; // so much of that belongs to it: the first letters are not loud
const QUIET = 0.2; // so loud, measured by the sentence, nobody speaks yet: it may be what is left of the voice of Agenity

/**
 * Where a sentence begins in a recording that goes on since long before. known is where the phone told the
 * first word of it, which is some time after it was said. All of these count samples.
 */
export function beginning(samples: Int16Array, rate: number, known: number) {
  const piece = Math.round(PIECE * rate), from = Math.max(0, Math.round(known - MOST * rate)), levels: number[] = [];
  for (let at = from; at + piece <= samples.length; at += piece) {
    let sum = 0;
    for (let i = at; i < at + piece; i += 2) sum += samples[i] * samples[i];
    levels.push(Math.sqrt(sum / (piece / 2)));
  }
  const loud = ([...levels].sort((a, b) => b - a)[2] ?? 0) * QUIET; // the loudest but two: a click is no voice
  let quiet = 0, met = false;
  for (let i = Math.min(levels.length - 1, Math.floor((known - from) / piece)); i >= 0; i--) {
    if (levels[i] > loud) { met = true; quiet = 0; continue; }
    if (met && ++quiet * PIECE >= GAP) return Math.max(from, Math.round(from + (i + quiet) * piece - BEFORE * rate));
  }
  return from;
}
