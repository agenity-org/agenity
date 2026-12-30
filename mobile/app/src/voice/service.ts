// The voice that Agenity has. It makes each sentence and this phone plays it. Where Agenity has none,
// and for a sentence that does not come, the phone speaks with its own. The page does the same
// (web/src/lib/voice.js and speech.js), and what they work out alike is in web/src/lib.
import { useSyncExternalStore } from 'react';
import { headOf, louder, secondsOf, sized } from '../../../../web/src/lib/arriving.js';
import { breaths, spoken, voiceOf } from '../../../../web/src/lib/spoken.js';
import { liked } from '../liked';
import { line } from '../line/line';
import { languageName, phoneLanguage } from '../names';
import { ask, Refusal, state as app } from '../store';
import { phoneVoice } from './phone';
import { play } from './sound';

/** Who listens or who speaks for Agenity: "" for nobody, then this phone does it. */
type Half = { name: string; place?: string; state: string; languages: string[]; voices?: string[]; files?: unknown[] };
type Service = { listen: Half; speak: Half };
/** A sound as the phone can play it. */
export type Sound = { bytes: Uint8Array; kind: 'wav' | 'mp3'; seconds: number };
/** heard is false when the phone could not play it. */
export type Play = (sound: Sound, rate: number) => { heard: Promise<boolean>; stop(): void };

const SILENT = 5000; // so long nobody is heard, then the phone speaks
const LETTER = 120; // a voice on the processors beside Agenity gets so much for each letter instead
const NEAR = ['here', 'kubernetes']; // the places of such a voice
const AGAIN = 1000; // one that is busy is asked once more after this
const REST = 20_000; // one that did not answer is left alone for so long: nobody waits in vain for each sentence
const KNOWN = 1500; // so long the first sentence waits to know who speaks
const wait = (long: number) => new Promise<void>((done) => { setTimeout(done, long); });

let service: Service | null = null, asking: Promise<void> = Promise.resolve(), rests = 0;
const ears = new Set<() => void>();
export const useService = () => useSyncExternalStore((ear) => { ears.add(ear); return () => { ears.delete(ear); }; }, () => service, () => service);
/** Asks Agenity who listens and who speaks. A person can choose that on the page at any time. */
export function askService() {
  const now = (s: Service | null) => { service = s; for (const ear of ears) ear(); };
  return asking = ask<Service>('GET', '/speech').then(now, (e) => { if (e instanceof Refusal) now(null); });
}

const mine = () => liked.get().language || phoneLanguage();
const knows = (half: Half) => !half.languages?.length || half.languages.includes(mine().split('-')[0].toLowerCase());
const called = (name: string) => (/voice/i.test(name) ? `Agenity’s ${name[0].toLowerCase()}${name.slice(1)}` : name);
/** Whether Agenity's voice speaks now. */
function speaks() {
  const half = service?.speak;
  return half?.name && half.state === 'ready' && knows(half) && Date.now() >= rests && app().line.state === 'up' ? half : null;
}
const instead = (half: Half) => `${called(half.name)} ${half.state === 'starting' ? 'is still starting' : half.state === 'ready' ? 'does not answer' : 'does not work now'}, so this phone speaks for now.`;
/** Who speaks, for the settings. voices is null when it is this phone, and why says why it is not Agenity. */
export function whoSpeaks(s: Service | null): { name: string; voices: string[] | null; why: string } {
  const half = s?.speak, phone = { name: 'The voice of this phone', voices: null };
  if (!half?.name) return { ...phone, why: '' };
  if (!knows(half)) return { ...phone, why: `${called(half.name)} does not speak ${languageName(mine())}, so this phone does.` };
  return half.state === 'ready' ? { name: called(half.name), voices: half.voices ?? [], why: '' } : { ...phone, why: instead(half) };
}
export const voiceName = (voice = '') => voice && voice[0].toUpperCase() + voice.slice(1);

/** A text in the pieces in which it is read. The first one is short, because somebody waits for it. */
export const pieces = (text: string): string[] => (speaks() ? breaths(spoken(text)) : spoken(text));

const loud = new Map<string, { peak: number; sum: number; n: number }>(); // what is known of how loud each voice is
/** The sound with its true size in the head, and as loud as people expect a voice. */
function playable(bytes: Uint8Array, text: string, voice: string): Sound | null {
  const head = headOf(bytes);
  if (!head) return { bytes, kind: bytes[0] === 0x52 ? 'wav' : 'mp3', seconds: secondsOf(text) }; // 0x52 is the R of RIFF
  if ((bytes.byteOffset + head.at) % 2) return playable(bytes.slice(), text, voice); // samples of two bytes begin at an even place
  const samples = new Int16Array(bytes.buffer, bytes.byteOffset + head.at, Math.floor(Math.min(head.size, bytes.length - head.at) / 2));
  if (samples.length < head.rate / 20) return null; // there is nothing to hear
  sized(bytes, head);
  let known = loud.get(voice);
  if (!known) loud.set(voice, known = { peak: 0, sum: 0, n: 0 });
  const more = louder(Float32Array.from({ length: Math.ceil(samples.length / 4) }, (_, i) => samples[i * 4] / 32768), known); // each fourth tells enough
  if (more > 1.05) for (let i = 0; i < samples.length; i++) samples[i] = Math.max(-32768, Math.min(32767, samples[i] * more));
  return { bytes, kind: 'wav', seconds: samples.length / head.rate };
}

async function make(text: string, voice: string, near: boolean): Promise<Sound | null> {
  const until = Date.now() + Math.max(SILENT, near ? text.length * LETTER : 0);
  const question = new TextEncoder().encode(JSON.stringify({ text, ...(voice ? { voice } : {}) }));
  for (let again = true; ; again = false) {
    const a = await line.sound('/api/v1/speech/say', 'application/json', question, until - Date.now()).catch(() => null);
    if (a?.status === 200) return playable(a.body, text, voice);
    if (!a || !again || until - Date.now() < 2 * AGAIN) return null;
    await wait(AGAIN);
  }
}
let ahead: { text: string; voice: string; sound: Promise<Sound | null> } | null = null; // the next one, made while one is heard

type Tells = { onSound?(): void; onNote?(note: string): void };
/**
 * Reads a piece out, and has the next one made meanwhile. by is the agent who speaks, "" for Agenity itself.
 * onSound comes when it begins to be heard, and onNote says in one line why the phone speaks, or "".
 */
export function say(text: string, by: string, next?: string, { onSound = () => {}, onNote = () => {} }: Tells = {}) {
  let over = false, now: { stop(): void } | null = null, go = () => {};
  const stopped = new Promise<void>((done) => { go = done; });
  async function run() {
    if (!service) await Promise.race([asking, wait(KNOWN)]);
    if (over) return;
    const { language, voice: its, natural, rate } = liked.get(), who = speaks();
    if (who) {
      const all = who.voices ?? [], voice = voiceOf(by, all, all.includes(natural) ? natural : all[0] ?? ''), near = NEAR.includes(who.place ?? '');
      const sound = await (ahead?.text === text && ahead.voice === voice ? ahead.sound : make(text, voice, near));
      if (over) return;
      ahead = null;
      if (sound) {
        if (next) ahead = { text: next, voice, sound: make(next, voice, near) }; // only now: some do one thing at a time
        const one = play(sound, rate);
        now = one;
        onSound(); onNote('');
        if (await one.heard || over) return;
      }
      rests = Date.now() + REST;
    }
    if (service?.speak.name && !over) {
      onNote(knows(service.speak) ? instead(service.speak) : '');
      if (service.speak.state !== 'ready') askService(); // it may work again
    }
    const one = phoneVoice.say(text, { language, voice: its, rate, deeper: !!by });
    now = one;
    onSound();
    await one.done;
  }
  return { done: Promise.race([run(), stopped]), stop() { over = true; ahead = null; now?.stop(); go(); } };
}
