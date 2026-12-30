// For the tests of the screens in a browser: they say what is heard, and hear what is said.
import { wav } from '../../../../web/src/lib/arriving.js';
import type { Ear, Voice } from './talk';

type Test = { heard?: (words: string, final: boolean) => void; said: string[]; played: { text: string; whole: boolean; loud: boolean; seconds: number; rate: number }[]; speaks: boolean; mute: number; records: boolean; ends?: () => void; allowed: boolean | Promise<boolean> };
export const test: Test = { said: [], played: [], speaks: false, mute: 0, records: true, allowed: true }; // mute: so many sounds do not begin
(globalThis as any).phoneTest = test;

const HEARD = 3; // seconds: somebody speaks in the last one and a half of them
const recording = () => new Uint8Array(wav(Float32Array.from({ length: HEARD * 16000 }, (_, i) => (i < 24000 ? 0 : Math.sin(i / 7) * 0.3))));
export const phoneEar: Ear = {
  whileSpeaking: true,
  records: true,
  allowed: async () => test.allowed,
  languages: async () => ['de-DE', 'en-GB', 'en-US', 'tr-TR'],
  listen({ records, onWords, onLevel }) {
    const beat = setInterval(() => onLevel(0.3 + Math.random() * 0.5), 120);
    test.heard = onWords;
    const stop = () => { clearInterval(beat); if (test.heard === onWords) test.heard = undefined; };
    return { stop, async finish() { stop(); return records && test.records ? { bytes: recording(), since: Date.now() - HEARD * 1000 } : null; } };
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
