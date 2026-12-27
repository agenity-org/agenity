// Hands the microphone to the page as sound of 16 kHz, in pieces of 64 ms (see src/lib/speech.js).
const PIECE = 1024;

class Ear extends AudioWorkletProcessor {
  piece = new Float32Array(PIECE);
  length = 0;
  sum = 0; // of the samples that become the next one: their mean, so that no high tone turns into a low one
  count = 0;
  due = 0;

  process([input]) {
    for (const v of input?.[0] ?? []) {
      this.sum += v; this.count++; this.due += 16000;
      if (this.due < sampleRate) continue; // sampleRate is that of the browser
      this.due -= sampleRate;
      this.piece[this.length++] = this.sum / this.count;
      this.sum = this.count = 0;
      if (this.length < PIECE) continue;
      this.port.postMessage(this.piece, [this.piece.buffer]);
      this.piece = new Float32Array(PIECE);
      this.length = 0;
    }
    return true;
  }
}
registerProcessor("ear", Ear);
