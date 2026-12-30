// Hands the microphone to the page as sound of 16 kHz, in pieces of 64 ms (see src/lib/speech.js). With each piece goes what
// the page itself played in that time, and how loud: that is the second input. A page of before has none, and gets the piece alone.
const RATE = 16000, PIECE = 1024;
// 16 kHz hold tones up to 8 kHz. What is higher has to go first, or it comes back as a low tone that nobody
// made, just where s, sh, f and t are. So each new sample is a weighted sum of the samples 1.5 ms before and
// after it (a sinc under a Blackman window), and the weights are those for its own moment, which with 44.1 kHz
// lies between two samples.
const HALF = Math.round(sampleRate * 0.0015), TAPS = 2 * HALF; // sampleRate is that of the browser
const HIGHEST = 7600 / sampleRate;

function weightsFor(late) { // late: how long before the newest sample the moment was, in samples
  const w = new Float32Array(TAPS);
  let sum = 0;
  for (let i = 0; i < TAPS; i++) {
    const t = i - HALF - late, x = 2 * Math.PI * HIGHEST * t, at = Math.PI * t / HALF;
    if (Math.abs(t) < HALF) w[i] = (x ? Math.sin(x) / x : 1) * (0.42 + 0.5 * Math.cos(at) + 0.08 * Math.cos(2 * at));
    sum += w[i];
  }
  return w.map((v) => v / sum);
}

class Ear extends AudioWorkletProcessor {
  piece = new Float32Array(PIECE);
  plays = new Float32Array(PIECE);
  length = 0;
  heard = new Float32Array(2 * TAPS); // the last samples, twice, so that they always lie in a row
  given = new Float32Array(2 * TAPS); // and those that the page played
  at = 0;
  due = 0;
  weights = new Map(); // one entry with 48 kHz, 160 with 44.1 kHz
  own = 0; // the squares of what the page played since the last piece, and how many samples that were
  samples = 0;

  process([input, played]) {
    this.samples += input?.[0]?.length ?? 0;
    for (const v of played?.[0] ?? []) this.own += v * v;
    const sound = input?.[0] ?? [];
    for (let n = 0; n < sound.length; n++) {
      this.at = (this.at || TAPS) - 1; // the newest comes first
      this.heard[this.at] = this.heard[this.at + TAPS] = sound[n];
      this.given[this.at] = this.given[this.at + TAPS] = played?.[0]?.[n] ?? 0;
      this.due += RATE;
      if (this.due < sampleRate) continue;
      this.due -= sampleRate;
      let w = this.weights.get(this.due), sum = 0, own = 0;
      if (!w) this.weights.set(this.due, w = weightsFor(this.due / RATE));
      for (let i = 0; i < TAPS; i++) { sum += w[i] * this.heard[this.at + i]; own += w[i] * this.given[this.at + i]; }
      this.plays[this.length] = own;
      this.piece[this.length++] = sum;
      if (this.length < PIECE) continue;
      const { piece, plays } = this;
      if (played) this.port.postMessage({ piece, own: Math.sqrt(this.own / this.samples), played: plays }, [piece.buffer, plays.buffer]);
      else this.port.postMessage(piece, [piece.buffer]);
      this.own = this.samples = 0;
      this.piece = new Float32Array(PIECE);
      this.plays = new Float32Array(PIECE);
      this.length = 0;
    }
    return true;
  }
}
registerProcessor("ear", Ear);
