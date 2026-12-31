// For the tests of the screens in a browser: they say what is heard, and hear what is said.
import { wav } from '../../../../web/src/lib/arriving.js';
import { lackOf, type Lack } from './lack';
import type { Ear, Voice } from './talk';

type Words = (words: string, final: boolean) => void;
type Test = { heard?: Words; words?: Words; over?: () => void; voice: [number, number][]; room: number; said: string[]; played: { text: string; whole: boolean; loud: boolean; seconds: number; rate: number }[]; speaks: boolean; mute: number; records: boolean; unseen: boolean; ends?: () => void; allowed: boolean | Promise<boolean>; lacks?: [error: string, message: string]; lackOf: typeof lackOf; tries: number[] };
export const test: Test = { voice: [], room: 0.1, said: [], played: [], speaks: false, mute: 0, records: true, unseen: true, allowed: true, lackOf, tries: [] }; // lacks: what its recognizer says instead of listening; tries: when it was asked to listen. mute: so many sounds do not begin. heard: somebody has said this; words: only the phone tells it. voice: from when to when somebody speaks. room: how loud it is there
(globalThis as any).phoneTest = test;

const LATE = 600; // so long after its beginning a word is known
const speaks = (at: number) => test.voice.some(([from, to]) => at >= from && at < to);
/** What there was to hear since then. */
const recording = (since: number) => new Uint8Array(wav(Float32Array.from({ length: (Date.now() - since) * 16 }, (_, i) => (speaks(since + i / 16) ? Math.sin(i / 7) * 0.3 : 0))));
export const phoneEar: Ear = {
  whileSpeaking: true,
  records: true,
  get unseen() { return test.unseen; },
  allowed: async () => test.allowed,
  languages: async () => ['de-DE', 'en-GB', 'en-US', 'tr-TR'],
  listen({ records, onBegin, onWords, onLevel, onEnd, onLack }) {
    const since = Date.now();
    test.tries.push(since);
    const lack: Lack | null = test.lacks ? lackOf(...test.lacks, navigator.onLine) : null;
    if (lack) { const says = setTimeout(() => onLack(lack), 20), stop = () => clearTimeout(says); return { stop, async finish() { stop(); return null; } }; } // as a phone: it says so a moment later
    const begins = setTimeout(onBegin, 20), beat = setInterval(() => onLevel((speaks(Date.now()) ? 0.7 : test.room) + Math.random() * 0.05), 100);
    const heard: Words = test.heard = (words, final) => { test.voice.push([Date.now() - LATE, Date.now()]); onLevel(0.7); onWords(words, final); };
    test.words = onWords; test.over = onEnd;
    const stop = () => { clearTimeout(begins); clearInterval(beat); if (test.heard === heard) test.heard = undefined; };
    return { stop, async finish() { stop(); return records && test.records ? { bytes: recording(since), since } : null; } };
  },
};
export const phoneVoice: Voice = {
  voices: async () => [{ id: 'a', name: 'Anna', language: 'en-US', good: true }],
  say(text) {
    let stop = () => {};
    const done = new Promise<void>((resolve) => { test.said.push(text); test.speaks = true; stop = () => { test.speaks = false; resolve(); }; test.ends = stop; });
    return { done, stop: () => stop() };
  },
};
