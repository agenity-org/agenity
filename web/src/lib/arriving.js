// Plays the sound of a voice while it still arrives, so that the person hears the first word as soon as it
// is made. That goes with a WAV of one channel and 16 bit: its samples can be used one by one. A browser
// takes an mp3 only when all of it is there, so speech.js plays that as before.

const HEAD = 4096; // the head of a WAV is not longer
const AHEAD = 0.25; // so many seconds of sound are there before it begins, for a network and a page that are not even
const BURST = 0.05; // what comes in so many seconds after the first of it was made before, and says nothing about the pace
const PACE = 0.1; // after so many seconds one can say how fast it comes
const SPOKEN = 12; // letters in a second. The natural voice speaks 16: rather a little too long than too short
const FAST = 20; // no voice speaks more
const SURE = 0.3; // seconds of voice after which its loudness is known well enough
const SOON = 0.02; // the browser needs a moment to begin
const EDGE = 0.005; // where a sound has to end in the middle it does so within this, or it clicks
const SPARE = 0.01; // a part that was placed so long before its time is surely in it

const glued = (a, b) => { const all = new Uint8Array(a.length + b.length); all.set(a); all.set(b, a.length); return all; };
const joined = (parts) => { const all = new Float32Array(parts.reduce((n, p) => n + p.length, 0)); let at = 0; for (const p of parts) { all.set(p, at); at += p.length; } return all; };

/** About how many seconds a voice needs for a text. */
export const secondsOf = (text) => Math.max(1, text.length / SPOKEN);

/** What is left of a text of which so many seconds were heard: rather some words too few than one of them twice. */
export function restOf(text, seconds) {
  const at = text.indexOf(" ", Math.ceil(seconds * FAST));
  return at < 0 ? "" : text.slice(at + 1);
}

/**
 * Reads the first bytes of a sound: { at, rate, size } when it is a WAV that can be played while it arrives, false when
 * not, null when more of it has to come first. at is where the samples begin. Who writes a WAV while it makes it does not
 * know its size, and says 0 or the biggest number there is.
 */
export function headOf(bytes) {
  const v = new DataView(bytes.buffer, bytes.byteOffset, bytes.length), word = (at) => String.fromCharCode(...bytes.subarray(at, at + 4));
  if (bytes.length < 12) return null;
  if (word(0) !== "RIFF" || word(8) !== "WAVE") return false;
  for (let at = 12, rate = 0; at + 8 <= bytes.length;) {
    const size = v.getUint32(at + 4, true);
    if (word(at) === "data") return rate ? { at: at + 8, rate, size: size || Infinity } : false;
    if (word(at) === "fmt ") {
      if (at + 24 > bytes.length) return null;
      const [form, channels, bits] = [v.getUint16(at + 8, true), v.getUint16(at + 10, true), v.getUint16(at + 22, true)];
      if (form !== 1 || channels !== 1 || bits !== 16) return false;
      rate = v.getUint32(at + 12, true);
    }
    at += 8 + size + (size % 2);
  }
  return bytes.length < HEAD ? null : false;
}

/** Writes the true sizes into the head of a WAV that is all there: not every player goes on without them. */
export function sized(bytes, head) {
  const v = new DataView(bytes.buffer, bytes.byteOffset, bytes.length);
  v.setUint32(4, bytes.length - 8, true);
  v.setUint32(head.at - 4, Math.min(head.size, bytes.length - head.at), true);
  return bytes;
}

/** The samples as a WAV of 16 bit, at the rate that who writes speech down wants. */
export function wav(samples, rate = 16000) {
  const b = new DataView(new ArrayBuffer(44 + samples.length * 2));
  const word = (at, w) => [...w].forEach((c, i) => b.setUint8(at + i, c.charCodeAt(0)));
  word(0, "RIFF"); b.setUint32(4, 36 + samples.length * 2, true); word(8, "WAVEfmt ");
  b.setUint32(16, 16, true); b.setUint16(20, 1, true); b.setUint16(22, 1, true);
  b.setUint32(24, rate, true); b.setUint32(28, rate * 2, true); b.setUint16(32, 2, true); b.setUint16(34, 16, true);
  word(36, "data"); b.setUint32(40, samples.length * 2, true);
  samples.forEach((v, i) => b.setInt16(44 + i * 2, Math.max(-1, Math.min(1, v)) * 32767, true));
  return b.buffer;
}

/**
 * How much louder a voice is played, so that each is as loud as people expect one, whatever its
 * service sends: 1 to 8 times. The loudest moment stays below the most that a speaker can do.
 * heard is what is known of this voice already, and learns from these samples.
 */
export function louder(samples, heard = { peak: 0, sum: 0, n: 0 }) {
  for (const v of samples) {
    const a = Math.abs(v);
    if (a > heard.peak) heard.peak = a;
    if (a > 0.003) { heard.sum += v * v; heard.n++; } // the pauses say nothing about the voice
  }
  return heard.n ? Math.max(1, Math.min(8, 0.1 / Math.sqrt(heard.sum / heard.n), 0.95 / heard.peak)) : 1;
}

/**
 * Changes a sound from one rate to another, part by part, as if it were in one piece. A browser does that for each part alone,
 * and one hears a click where two of them meet. A new sample is a weighted sum of the 32 around it (a sinc under a Blackman
 * window), as in public/ear.worklet.js. Without a part it returns the end.
 */
export function rateChange(from, to) {
  if (from === to) return (part) => part ?? new Float32Array(0);
  let a = from, b = to;
  while (b) [a, b] = [b, a % b];
  const up = to / a, down = from / a, high = Math.min(1, to / from), half = Math.ceil(16 / high), weights = [];
  const weightsFor = (late) => {
    const w = Float32Array.from({ length: 2 * half }, (_, i) => {
      const t = i - half + 1 - late / up, x = Math.PI * high * t, at = (Math.PI * t) / half;
      return (x ? Math.sin(x) / x : 1) * (0.42 + 0.5 * Math.cos(at) + 0.08 * Math.cos(2 * at));
    });
    const sum = w.reduce((n, v) => n + v, 0);
    return w.map((v) => v / sum);
  };
  let kept = new Float32Array(half - 1), late = 0;
  return (part = new Float32Array(half)) => {
    kept = joined([kept, part]);
    const made = [];
    let at = 0;
    for (; at + 2 * half <= kept.length; late %= up) {
      const w = (weights[late] ??= weightsFor(late));
      let sum = 0;
      for (let i = 0; i < w.length; i++) sum += w[i] * kept[at + i];
      made.push(sum);
      late += down;
      at += Math.floor(late / up);
    }
    kept = kept.slice(at);
    return Float32Array.from(made);
  };
}

/**
 * Plays a WAV while it arrives. reader gives its bytes, and bytes are those that have come already, with the head. It is
 * ready, and what this returns is there, when enough has come that it does not have to stop later: with a service that makes
 * the sound faster than one hears it that is a moment, with a slower one a part of it. When it has to stop all the same it
 * collects anew, so that it stops once and does not stutter.
 *   seconds   about how long the sound is
 *   asked     when it was asked for, in ms of performance.now()
 *   patience  so many ms nothing may be heard in the middle, then it is over
 *   heard     that of louder()
 *   out       where the sound goes
 * Returns begin(ended, onSound), stop() and whole, which comes when all of it has arrived. ended gets the seconds that were
 * heard when the rest does not come. onSound says when it falls silent in the middle, and when it goes on.
 */
export async function arriving(c, reader, bytes, head, { seconds, asked, patience, heard, out }) {
  const rate = c.sampleRate, change = rateChange(head.rate, rate), loud = c.createGain(), edge = c.createGain();
  loud.connect(edge); edge.connect(out); edge.gain.value = 0;
  let half = new Uint8Array(0), open = head.size; // a sample can come in two halves; so many bytes of sound are still to come
  let came = 0, first = 0, burst = 0; // the seconds of sound that have come, when the first did, and how much came with it
  let waits = [], all = false, broken = false; // what is not planned yet, and whether that is the end
  let ends = 0, last = null, played = 0; // where the planned sound ends in samples of the context, its last part, and how many seconds it has
  let wanted = 1, gain = 0, since = 0; // how much louder it should be by all that has come, how much louder it is played, and from when on
  let begun = false, over = false, late, ended, onSound, ready, fails;
  const enoughCame = new Promise((yes, no) => { ready = yes; fails = no; });

  /** One more part to play. How loud it is, is learned here: at the moment when all of them are planned that would take too long. */
  function add(part) { if (part.length) { waits.push(part); wanted = louder(part, heard); } }
  function take(some) {
    const b = glued(half, some.subarray(0, open)), n = b.length >> 1, v = new DataView(b.buffer), now = performance.now() / 1000;
    open -= Math.min(open, some.length);
    half = b.slice(2 * n);
    if (!n) return;
    first ||= now; came += n / head.rate;
    if (now - first < BURST) burst = came;
    add(change(Float32Array.from({ length: n }, (_, i) => v.getInt16(2 * i, true) / 32768)));
    goOn();
  }
  /** Whether what is there lasts until the rest has come. A service that is busy at first is not taken for a faster one than it is. */
  function enough() {
    if (all) return true;
    const now = performance.now() / 1000, ahead = waits.reduce((n, p) => n + p.length, 0) / rate - AHEAD;
    const pace = Math.max(came / (now - asked / 1000), now - first >= PACE ? (came - burst) / (now - first) : 0);
    return ahead >= 0 && ahead >= Math.max(0, seconds - came) * (1 / pace - 1);
  }
  function goOn() {
    if (over) return;
    if (last) return plan();
    if (!enough()) return;
    if (!begun) return ready();
    if (!waits.length) return end();
    clearTimeout(late);
    plan();
    onSound(true);
  }
  /**
   * Plans what waits, right after what is planned. The clock does not wait for the page, and a part that is placed when its time
   * is over begins late: then it still sounds when the next one begins, and one hears a crackle. So the clock is read when the
   * part is ready, and once more when it is placed. Until then the edge is shut there, and nobody hears one that was too late.
   */
  function plan() {
    if (!waits.length) return;
    const part = joined(waits), buffer = c.createBuffer(1, part.length, rate);
    buffer.copyToChannel(part, 0);
    let now, start, at, source;
    for (let soon = SOON; ; soon *= 2) {
      now = c.currentTime; start = last ? ends : Math.ceil((now + soon) * rate); at = start / rate;
      source = c.createBufferSource();
      source.buffer = buffer;
      source.connect(loud);
      source.start(at);
      if (at - c.currentTime >= SPARE) break;
      source.stop(); source.disconnect();
      if (last) return; // it goes on when the last one has ended
    }
    waits = [];
    // As loud as it seems by all that has come. Once that is known well it changes by at most 6 dB in a second, and before the
    // part begins. Only a moment that would be too loud for the speaker has to be met in time.
    const from = Math.max(now, since), most = heard.n < SURE * rate ? 8 : 2 ** (at - from);
    if (gain) {
      loud.gain.setValueAtTime(gain, from);
      gain = Math.min(Math.max(1, 0.95 / heard.peak), Math.max(gain / most, Math.min(gain * most, wanted)));
      loud.gain.linearRampToValueAtTime(gain, at);
    } else loud.gain.setValueAtTime(gain = wanted, 0);
    since = at;
    if (last) edge.gain.cancelScheduledValues(at - EDGE); // it does not end there any more
    else { edge.gain.setValueAtTime(0, at); edge.gain.linearRampToValueAtTime(1, at + EDGE); }
    source.onended = () => { if (last === source && !over) { last = null; dry(); } };
    last = source; ends = start + part.length; played += part.length / rate;
    edge.gain.setValueAtTime(1, ends / rate - EDGE); edge.gain.linearRampToValueAtTime(0, ends / rate);
  }
  /** All that was planned has been heard. */
  function dry() {
    if (all && !waits.length) return end();
    onSound(false);
    late = setTimeout(() => { broken = true; end(); }, patience);
    goOn();
  }
  function end() { stop(); ended(broken ? played : undefined); }
  function stop() { over = true; clearTimeout(late); edge.disconnect(); reader.cancel().catch(() => {}); }

  const whole = (async () => {
    try {
      take(bytes.subarray(head.at));
      for (;;) {
        const { value, done } = await reader.read();
        if (over) throw new Error("hung up"); // so nobody asks for the next piece
        if (done) break;
        take(value);
      }
      if (!came) throw new Error("no sound");
      if (last || waits.length) add(change());
    } catch (e) { broken = true; if (!begun) fails(e); throw e; } finally { all = true; goOn(); }
  })();
  whole.catch(() => {}); // enoughCame or ended says it too
  await enoughCame;
  return {
    whole, stop,
    begin(...who) { [ended, onSound] = who; begun = true; plan(); if (!last) end(); },
  };
}
