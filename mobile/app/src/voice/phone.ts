// For the tests of the screens in a browser: they say what is heard, and hear what is said.
import type { Ear, Voice } from './talk';

type Test = { heard?: (words: string, final: boolean) => void; said: string[]; played: { text: string; whole: boolean; loud: boolean; seconds: number; rate: number }[]; speaks: boolean; ends?: () => void; allowed: boolean | Promise<boolean> };
export const test: Test = { said: [], played: [], speaks: false, allowed: true };
(globalThis as any).phoneTest = test;

export const phoneEar: Ear = {
  whileSpeaking: true,
  allowed: async () => test.allowed,
  languages: async () => ['de-DE', 'en-GB', 'en-US', 'tr-TR'],
  listen({ onWords, onLevel }) {
    const beat = setInterval(() => onLevel(0.3 + Math.random() * 0.5), 120);
    test.heard = onWords;
    return () => { clearInterval(beat); test.heard = undefined; };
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
