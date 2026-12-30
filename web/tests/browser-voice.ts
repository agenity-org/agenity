// A browser with a voice and a microphone. The browser of the tests does not turn speech into
// text and has no voice, so both are stand-ins here, in the form that browsers give them (Web
// Speech API). Its microphone hears a sound file.
import { writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { Page } from "@playwright/test";
import { wav } from "../src/lib/speech.js";

/** Seconds of something like speech: a deep voice that says four syllables in a second. */
export const voice = (seconds: number, loud = 0.3, rate = 16000) => Float32Array.from({ length: seconds * rate }, (_, i) => {
  const t = i / rate, tone = [1, 2, 3, 4, 5, 6].reduce((n, h) => n + Math.sin(2 * Math.PI * 140 * h * t + 3 * Math.sin(5 * t)) / h, 0);
  return loud * tone * Math.max(0, Math.sin(2 * Math.PI * 2 * t)) ** 0.5;
});
export const silence = (seconds: number) => new Float32Array(seconds * 16000);
const FILE = join(tmpdir(), `agenity-microphone-${process.pid}.wav`);
writeFileSync(FILE, Buffer.from(wav(Float32Array.from([...silence(1), ...voice(1.5), ...silence(60)]))));

/** For test.use: the microphone of the page hears one sentence after a second, then silence. */
export const MICROPHONE = { locale: "en-GB", launchOptions: { args: ["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", `--use-file-for-fake-audio-capture=${FILE}`] } };

/** The text of a sentence for each sound that the service gets. A sentence only grows while somebody speaks it, so a shorter sound begins the next one. */
export function numbered() {
  let n = 0, before = 0;
  return (sound: Buffer) => { if (!n || sound.length < before) n++; before = sound.length; return `Sentence ${n}.`; };
}

/** Gives the page a browser that can hear and speak, or only one of them, and signs it in. */
export async function withVoice(page: Page, { hears = true, speaks = true } = {}) {
  await page.addInitScript(([hears, speaks]) => {
    localStorage.setItem("chepherd-token", "x");
    const w = window as any;
    w.ears = []; w.read = []; w.voices = []; w.spoke = []; w.pitch = [];
    class Ear {
      on = false; onaudiostart: any; onresult: any; onerror: any; onend: any; lang = "";
      constructor() { w.ears.push(this); }
      from: string | undefined; // the name of the microphone that the page gave it
      start(track?: MediaStreamTrack) { this.on = true; this.from = track?.label; }
      abort() { this.on = false; }
      last: string | undefined; // what it still says after the end, as browsers do
      stop() { this.on = false; if (this.last) this.hears(this.last); this.onend?.(); }
      hears(...parts: string[]) { this.onresult({ results: parts.map((transcript) => [{ transcript }]) }); }
    }
    Object.defineProperty(w, "SpeechRecognition", { value: undefined, configurable: true });
    Object.defineProperty(w, "webkitSpeechRecognition", { value: hears ? Ear : undefined, configurable: true });
    const voice = { now: null as any, speak(u: any) { if (u.text) { w.read.push(u.text); w.spoke.push([u.voice?.name ?? "", u.rate, u.lang]); w.pitch.push(u.pitch); voice.now = u; u.onstart?.(); } }, cancel() { const u = voice.now; voice.now = null; u?.onend?.(); }, getVoices: () => w.voices, ends() { const u = voice.now; voice.now = null; u.onend(); } };
    // The real one takes no voice that a page has made up.
    w.SpeechSynthesisUtterance = class { voice: any = null; rate = 1; pitch = 1; lang = ""; onstart: any; onend: any; onerror: any; constructor(public text: string) {} };
    Object.defineProperty(w, "speechSynthesis", { value: speaks ? voice : undefined, configurable: true });
  }, [hears, speaks]);
}
