// The voice that Agenity has, and its ear. It makes each sentence and this phone plays it, and it writes down
// what the phone has recorded. Where Agenity has none, and for a sentence that does not come, the phone does it
// with what it has itself. The page does the same
// (web/src/lib/voice.js and speech.js), and what they work out alike is in web/src/lib.
import { useSyncExternalStore } from 'react';
import { headOf, louder, secondsOf, sized, wav } from '../../../../web/src/lib/arriving.js';
import { breaths, spoken, voiceOf } from '../../../../web/src/lib/spoken.js';
import { liked } from '../liked';
import { line } from '../line/line';
import { languageName, phoneLanguage } from '../names';
import { ask, Refusal, state as app } from '../store';
import { beginning } from './beginning';
import { phoneEar, phoneVoice } from './phone';
import { prepare } from './sound';
import type { Recording } from './talk';

/** Who listens or who speaks for Agenity: "" for nobody, then this phone does it. */
type Half = { name: string; place?: string; state: string; languages: string[]; voices?: string[]; files?: unknown[] };
type Service = { listen: Half; speak: Half };
type Does = keyof Service;
/** A sound as the phone can play it. */
export type Sound = { bytes: Uint8Array; kind: 'wav' | 'mp3'; seconds: number };
/** A sound that lies ready in the phone. heard is false when the phone could not play it. Who does not play it drops it. */
export type Ready = { play(): { heard: Promise<boolean>; stop(): void }; drop(): void };
export type Prepare = (sound: Sound, rate: number) => Ready | null;

const SILENT = 5000; // so long nobody is heard, then the phone speaks
const LETTER = 120; // a voice on the processors beside Agenity gets so much for each letter instead
const NEAR = ['here', 'kubernetes']; // the places of such a voice
const AGAIN = 1000; // one that is busy is asked once more after this
const REST = 20_000; // who did not understand a sentence is left alone for so long: nobody waits in vain for each one
const KNOWN = 1500; // so long the first sentence waits to know who speaks
const JUST = 200; // so many letters of what was said before go with a sound, see web/src/lib/speech.js
const WENT_ON = 10_000; // who speaks again so soon goes on with what they said
const LONGEST = 120; // seconds of sound that a service takes at once
const wait = (long: number) => new Promise<void>((done) => { setTimeout(done, long); });

let service: Service | null | undefined, asking: Promise<void> = Promise.resolve(); // undefined: nobody knows yet
let rests = 0; // until then Agenity does not listen
let phones = { answer: '', note: '' }; // the answer that the phone reads to its end, and the line that says why
const ears = new Set<() => void>();
export const useService = () => useSyncExternalStore((ear) => { ears.add(ear); return () => { ears.delete(ear); }; }, () => service ?? null, () => service ?? null);
/** Asks Agenity who listens and who speaks. A person can choose that on the page at any time. */
export function askService() {
  const now = (s: Service | null) => { service = s; for (const ear of ears) ear(); };
  return asking = ask<Service>('GET', '/speech').then(now, (e) => { if (e instanceof Refusal) now(null); });
}

const mine = () => liked.get().language || phoneLanguage();
const knows = (half: Half) => !half.languages?.length || half.languages.includes(mine().split('-')[0].toLowerCase());
const called = (name: string) => (/voice/i.test(name) ? `Agenity’s ${name[0].toLowerCase()}${name.slice(1)}` : name);
/** Agenity's half, when it does it now. One with files works only in a browser. */
function does(what: Does) {
  const half = service?.[what];
  return half?.name && half.state === 'ready' && !half.files && knows(half) && (what === 'speak' || Date.now() >= rests) && app().line.state === 'up' ? half : null;
}
const instead = (what: Does, half: Half) => `${called(half.name)} ${half.state === 'starting' ? 'is still starting' : half.state === 'ready' ? 'does not answer' : 'does not work now'}, so this phone ${what}s for now.`;
/** Why this phone does it itself, where Agenity should. What does not work may do so again. */
function why(what: Does) {
  const half = service?.[what];
  if (!half?.name || half.files || !knows(half)) return '';
  if (half.state !== 'ready') askService();
  return instead(what, half);
}
/** Who listens or speaks, for the settings. voices is null when it is this phone, and why says why it is not Agenity. */
export function who(what: Does, s: Service | null): { name: string; voices: string[] | null; why: string } {
  const half = s?.[what], phone = { name: what === 'speak' ? 'The voice of this phone' : 'This phone', voices: null };
  if (!half?.name || half.files || (what === 'listen' && !phoneEar.records)) return { ...phone, why: '' };
  if (!knows(half)) return { ...phone, why: `${called(half.name)} does not ${what === 'speak' ? 'speak' : 'understand'} ${languageName(mine())}, so this phone does.` };
  return half.state === 'ready' ? { name: called(half.name), voices: half.voices ?? [], why: '' } : { ...phone, why: instead(what, half) };
}
export const voiceName = (voice = '') => voice && voice[0].toUpperCase() + voice.slice(1);

/** A text in the pieces in which it is read. The first one is short, because somebody waits for it. */
export const pieces = (text: string): string[] => (does('speak') ? breaths(spoken(text)) : spoken(text));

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
  const long = Math.max(SILENT, near ? text.length * LETTER : 0);
  const question = new TextEncoder().encode(JSON.stringify({ text, ...(voice ? { voice } : {}) }));
  const asks = async (most: number) => {
    const a = await line.sound('/api/v1/speech/say', 'application/json', question, most).catch(() => null);
    return a?.status === 200 ? playable(a.body, text, voice) : null;
  };
  const begun = Date.now(), sound = await asks(long);
  if (sound) return sound;
  await wait(Math.max(0, begun + AGAIN - Date.now()));
  return asks(long / 2);
}
/** A piece as it was made, and ready to be heard. */
type Piece = { sound: Sound; ready: Ready | null };
async function piece(text: string, voice: string, near: boolean, rate: number): Promise<Piece | null> {
  const sound = await make(text, voice, near);
  return sound && { sound, ready: prepare(sound, rate) };
}
let ahead: { text: string; voice: string; piece: Promise<Piece | null> } | null = null; // the next one, made while one is heard
const forget = () => { ahead?.piece.then((p) => p?.ready?.drop()); ahead = null; };

type Tells = { onSound?(): void; onNote?(note: string): void };
/**
 * Reads a piece out, and has the next one made meanwhile. by is the agent who speaks, "" for Agenity itself.
 * onSound comes when it begins to be heard, and onNote says in one line why the phone speaks, or "".
 * answer is that to which the piece belongs. A piece that cannot be heard is tried once more; then the phone reads this
 * answer to its end, in one voice, and the next answer begins with the voice of Agenity again.
 */
export function say(text: string, by: string, next?: string, { onSound = () => {}, onNote = () => {} }: Tells = {}, answer = '') {
  let over = false, now: { stop(): void } | null = null, go = () => {};
  const stopped = new Promise<void>((done) => { go = done; });
  async function run() {
    if (service === undefined) await Promise.race([asking, wait(KNOWN)]);
    if (over) return;
    const { language, voice: its, natural, rate } = liked.get(), taken = !!answer && phones.answer === answer, half = taken ? null : does('speak');
    let note = taken ? phones.note : null;
    if (half) {
      const all = half.voices ?? [], voice = voiceOf(by, all, all.includes(natural) ? natural : all[0] ?? ''), near = NEAR.includes(half.place ?? '');
      const kept = ahead?.text === text && ahead.voice === voice ? ahead.piece : null;
      if (kept) ahead = null; else forget();
      const made = await (kept ?? piece(text, voice, near, rate));
      if (over) { made?.ready?.drop(); return; }
      for (let tries = 2, ready = made?.ready; made && tries; tries--, ready = null) {
        ready ??= prepare(made.sound, rate);
        if (!ready) continue;
        if (next && !ahead) ahead = { text: next, voice, piece: piece(next, voice, near, rate) }; // only now: some do one thing at a time
        const one = now = ready.play();
        onSound(); onNote('');
        if (await one.heard || over) return;
      }
      forget();
      note = made ? '' : why('speak'); // a sound that this phone could not play is no fault of the service
      phones = { answer, note };
    }
    if (over) return;
    onNote(note ?? why('speak'));
    const one = phoneVoice.say(text, { language, voice: its, rate, deeper: !!by });
    now = one;
    onSound();
    await one.done;
  }
  return { done: Promise.race([run(), stopped]), stop() { over = true; forget(); now?.stop(); go(); } };
}

/** Whether the phone shall keep the sound of what it hears: Agenity may understand it better. */
export const records = () => phoneEar.records && (service === undefined || !!does('listen'));
let last = { text: '', at: 0 }; // what the person said before
/**
 * The text of a sentence, as Agenity understands it, or else the words of this phone. sounds are the recordings in
 * which it lies, and first is when the phone knew its first word. onNote is that of say().
 */
export async function understood(words: string, sounds: (Recording | null)[], first: number, onNote: (note: string) => void) {
  const half = does('listen'), before = Date.now() - last.at < WENT_ON ? last.text : '';
  let text = '';
  if (half && phoneEar.records) {
    const sound = sentence(sounds, first), near = NEAR.includes(half.place ?? '');
    if (sound) {
      const a = await line.sound(`/api/v1/speech/listen?language=${mine().split('-')[0].toLowerCase()}`, 'audio/wav', new Uint8Array(wav(sound.samples, sound.rate)),
        Math.max(SILENT, (sound.samples.length / sound.rate) * (near ? 1500 : 300)), encodeURIComponent([...before].slice(-JUST).join(''))).catch(() => null);
      if (a?.status === 200) { try { text = JSON.parse(new TextDecoder().decode(a.body)).text.trim(); } catch { /* it has understood nothing */ } } else rests = Date.now() + REST;
      if (!/[\p{L}\p{N}]/u.test(text)) text = ''; // a mark or a sign that nobody sees is no word: the words of the phone stay
    } else onNote(`${called(half.name)} got no recording of that, so this phone listened.`);
  }
  if (phoneEar.records && service && !does('listen')) onNote(why('listen'));
  last = { text: text || words, at: Date.now() };
  return last.text;
}
/** One sound of all the recordings, from where the person began to speak. null when there is none, or it is too long. */
function sentence(sounds: (Recording | null)[], first: number) {
  const parts: Int16Array[] = [];
  let rate = 0, long = 0, known = 0; // known: where in all of them the phone knew the first word
  for (const sound of sounds) {
    if (!sound) return null;
    const bytes = sound.bytes.byteOffset % 2 ? sound.bytes.slice() : sound.bytes, head = headOf(bytes);
    if (!head) return null;
    const samples = new Int16Array(bytes.buffer, bytes.byteOffset + head.at, Math.floor(Math.min(head.size, bytes.length - head.at) / 2));
    rate = head.rate;
    if (sound.since <= first) known = long + ((first - sound.since) / 1000) * rate;
    parts.push(samples); long += samples.length;
  }
  if (!long) return null;
  const all = new Int16Array(long);
  let at = 0;
  for (const part of parts) { all.set(part, at); at += part.length; }
  const said = all.subarray(beginning(all, rate, known));
  return said.length > LONGEST * rate ? null : { samples: Float32Array.from(said, (v) => v / 32767), rate };
}
