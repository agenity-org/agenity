// The natural voice on an iPhone, without one: src/voice/service.ts and sound.native.ts as they are, with a player that
// does what the log of iOS showed (December 2026, iOS 26.5). What a player is told to play counts at once, and which
// sound it holds only a moment later. So "play" right after "replace" plays the last sound again. That one is at its
// end: it ends once more, the player stands still, and the new sound lies in it unheard.
import { expect, test } from '@playwright/test';

const LATER = 40, ENDS = 30; // milliseconds until a player holds its new sound, and until one at its end has ended again
const RATE = 24000; // samples in a second

type Held = { uri: string; long: number; at: number } | null;
/** All that this phone has played, and what it holds. */
const phone = { files: new Map<string, Uint8Array>(), heard: [] as string[], said: [] as string[], players: new Set<Player>(), most: 0, keeps: new Set<Player>(), sessionsEnded: 0, atOnce: 0, playing: 0, broken: 0, long: 0.12 }; // long: seconds of each sound
const words = (uri: string) => { const b = phone.files.get(uri)!; return new TextDecoder().decode(b.subarray(44, 44 + new DataView(b.buffer, b.byteOffset).getUint32(40, true))).trim(); };

class Player {
  private shown: Held = null; // what the app sees in it
  private real: Held = null; // what it plays
  private rate = 0;
  private ear: ((s: object) => void) | null = null;
  private timer: ReturnType<typeof setTimeout> | undefined;
  constructor(uri: string | null) { this.shown = this.real = this.hold(uri); phone.players.add(this); phone.most = Math.max(phone.most, phone.players.size); }
  private hold(uri: string | null): Held { return uri ? { uri, long: phone.long, at: 0 } : null; }
  get currentTime() { return this.shown?.at ?? 0; }
  setPlaybackRate() {}
  addListener(_: string, ear: (s: object) => void) { this.ear = ear; return { remove: () => { this.ear = null; } }; }
  replace(uri: string | null) {
    this.pause();
    const next = this.shown = this.hold(uri);
    setTimeout(() => { this.real = next; if (this.rate) this.run(); }, LATER);
  }
  play() {
    phone.keeps.add(this); // from now on it keeps the session, also when nothing comes
    if (phone.broken > 0) { phone.broken--; return; }
    this.rate = 1; this.run();
  }
  pause() { this.rate = 0; this.halt(); }
  private halt() { if (this.timer) { clearTimeout(this.timer); this.timer = undefined; phone.playing--; } }
  private run() {
    this.halt();
    const sound = this.real;
    if (!sound) return;
    const again = sound.at >= sound.long;
    phone.playing++; phone.atOnce = Math.max(phone.atOnce, phone.playing);
    if (!again) sound.at = 0.001;
    this.timer = setTimeout(() => {
      this.halt(); this.rate = 0; sound.at = sound.long;
      if (!again) phone.heard.push(words(sound.uri));
      if (sound === this.shown) this.ear?.({ didJustFinish: true }); // of another sound the library tells nothing
    }, again ? ENDS : (sound.long - sound.at) * 1000);
  }
  release() { this.pause(); phone.players.delete(this); if (phone.keeps.delete(this) && !phone.keeps.size) phone.sessionsEnded++; }
}
class File {
  uri: string;
  constructor(folder: string, name: string) { this.uri = `${folder}/${name}`; }
  get exists() { return phone.files.has(this.uri); }
  create() { phone.files.set(this.uri, new Uint8Array()); }
  write(bytes: Uint8Array) { phone.files.set(this.uri, bytes); }
  delete() { phone.files.delete(this.uri); }
}
/** A WAV with these words in it, as the voice service sends it. */
function sound(text: string) {
  const said = Buffer.from(text.length % 2 ? `${text} ` : text), samples = Buffer.alloc(Math.round(phone.long * RATE) * 2), head = Buffer.alloc(52 + said.length);
  head.write('RIFF', 0); head.writeUInt32LE(head.length - 8 + samples.length, 4); head.write('WAVEfmt ', 8); head.writeUInt32LE(16, 16);
  head.writeUInt16LE(1, 20); head.writeUInt16LE(1, 22); head.writeUInt32LE(RATE, 24); head.writeUInt32LE(RATE * 2, 28); head.writeUInt16LE(2, 32); head.writeUInt16LE(16, 34);
  head.write('LIST', 36); head.writeUInt32LE(said.length, 40); said.copy(head, 44); head.write('data', head.length - 8); head.writeUInt32LE(samples.length, head.length - 4);
  for (let i = 0; i < samples.length / 2; i++) samples.writeInt16LE(Math.round(Math.sin(i / 10) * 9000), i * 2);
  return new Uint8Array(Buffer.concat([head, samples]));
}

type Say = typeof import('../src/voice/service').say;
let say: Say;
test.beforeAll(async () => {
  // What only a phone has stands in for itself, just while the voice is loaded.
  const voice = require.resolve('../src/voice/service'), native = require.resolve('../src/voice/sound.native');
  const natural = { name: 'Natural voice', place: 'iogrid', state: 'ready', languages: ['en'], voices: ['savannah'] };
  const stands: Record<string, object> = {
    [require.resolve('expo-audio')]: { createAudioPlayer: (uri: string | null) => new Player(uri) },
    [require.resolve('expo-file-system')]: { File, Paths: { cache: 'cache' } },
    [require.resolve('../src/liked')]: { liked: { get: () => ({ language: 'en-GB', voice: '', natural: '', rate: 1 }) } },
    [require.resolve('../src/names')]: { languageName: (l: string) => l, phoneLanguage: () => 'en-GB' },
    [require.resolve('../src/store')]: { ask: async () => ({ listen: natural, speak: natural }), Refusal: class extends Error {}, state: () => ({ line: { state: 'up' } }) },
    [require.resolve('../src/line/line')]: { line: { sound: async (_: string, __: string, body: Uint8Array) => ({ status: 200, body: sound(JSON.parse(new TextDecoder().decode(body)).text) }) } },
    [require.resolve('../src/voice/phone')]: { phoneEar: { records: true }, phoneVoice: { say: (text: string) => { phone.said.push(text); return { done: Promise.resolve(), stop() {} }; } } },
  };
  const put = (path: string, exports: object) => { require.cache[path] = { id: path, filename: path, loaded: true, exports } as unknown as NodeModule; };
  for (const [path, exports] of Object.entries(stands)) put(path, exports);
  put(require.resolve('../src/voice/sound'), require(native));
  const service = require(voice);
  for (const path of [...Object.keys(stands), voice, native, require.resolve('../src/voice/sound')]) delete require.cache[path];
  await service.askService();
  say = service.say;
});
test.beforeEach(() => { phone.heard = []; phone.said = []; phone.most = phone.sessionsEnded = phone.atOnce = phone.broken = 0; phone.long = 0.12; });
test.describe.configure({ mode: 'serial' }); // there is one phone

const sentences = (n: number, of: string) => Array.from({ length: n }, (_, i) => `Sentence ${i + 1} of ${of}.`);
async function read(all: string[], answer: string, notes: string[] = []) {
  for (const [i, text] of all.entries()) await say(text, '', all[i + 1], { onNote: (n) => { if (n) notes.push(n); } }, answer).done;
}

test('one sentence after the other is heard, each one once and to its end', async () => {
  const all = sentences(12, 'a long answer'), notes: string[] = [];
  await read(all, 'a1', notes);
  expect(phone.heard, 'in the natural voice').toEqual(all);
  expect(phone.said, 'in the voice of the phone').toEqual([]);
  expect(notes).toEqual([]);
  expect(phone.atOnce, 'never two at once').toBe(1);
  expect(phone.sessionsEnded, 'without a player iOS ends the session, and the ear with it').toBe(0);
  expect(phone.most, 'the one that is heard, and the next one').toBeLessThanOrEqual(2);
  expect(phone.files.size, 'nothing is left in the phone').toBe(0);
});

test('whoever speaks into an answer ends it, and the next one is heard whole', async () => {
  const all = sentences(3, 'the second answer');
  phone.long = 0.6;
  const one = say(all[0], '', all[1], {}, 'a2');
  await expect.poll(() => phone.playing).toBe(1);
  await expect.poll(() => phone.files.size, 'the next one lies ready').toBe(2);
  one.stop();
  await one.done;
  expect(phone.playing).toBe(0);
  await expect.poll(() => phone.files.size, 'also not the one that was ready').toBe(0);
  expect(phone.players.size).toBe(1);
  expect(phone.heard, 'it was not heard to its end').toEqual([]);
  phone.long = 0.12;
  await read(all, 'a3');
  expect(phone.heard).toEqual(all);
  expect(phone.sessionsEnded).toBe(0);
});

test('a player that does not begin gets a second one, and then the phone reads this answer', async () => {
  const notes: string[] = [];
  phone.broken = 1;
  await read(['It begins late.'], 'a4', notes);
  expect(phone.heard).toEqual(['It begins late.']);
  phone.broken = 2;
  await read(['It never begins.', 'Nor does this.'], 'a5', notes);
  expect(phone.said, 'one answer in one voice').toEqual(['It never begins.', 'Nor does this.']);
  await read(['Here I am again.'], 'a6', notes);
  expect(phone.heard).toEqual(['It begins late.', 'Here I am again.']);
  expect(notes, 'the service has answered').toEqual([]);
  expect(phone.sessionsEnded).toBe(0);
});
