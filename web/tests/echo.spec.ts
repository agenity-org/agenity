// The microphone of the page hears its loudspeaker (src/lib/speech.js). The other tests give it a microphone in which only a
// person speaks. Here it hears what the page plays, some time later and quieter, and somebody who speaks into it.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { test, expect, type Page } from "@playwright/test";
import { agent, standIn, type StandIn } from "./stand-in";
import { MICROPHONE, voice, withVoice } from "./browser-voice";
import { sentences, wav } from "../src/lib/speech.js";

const RATE = 16000;
/** Without the silence before and after it, and so loud on the average of what is not silent. */
function trimmed(sound: Float32Array, db: number) {
  const loud = (v: number) => Math.abs(v) > 0.02, from = sound.findIndex(loud), to = sound.findLastIndex(loud);
  const all = sound.slice(from, to), some = all.filter((v) => Math.abs(v) > 0.003), now = Math.sqrt(some.reduce((n, v) => n + v * v, 0) / some.length);
  return all.map((v) => (v * 10 ** (db / 20)) / now);
}
// Agenity reads with the voice of a person, see ear.spec.ts. Its last word ends with the sound.
const said = readFileSync(fileURLToPath(new URL("./says-a-sentence.wav", import.meta.url)));
const SPEECH = trimmed(Float32Array.from({ length: (said.length - 44) / 2 }, (_, i) => said.readInt16LE(44 + 2 * i) / 32768), -20);
const PERSON = (db: number, seconds = 1.6) => trimmed(voice(seconds, 0.3), db);

let api: StandIn;
let asked: string[], sent: string[], sounds: Float32Array[];

test.use(MICROPHONE);
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
  api.itself = {};
  asked = []; sent = []; sounds = [];
  api.voice.listen = api.voice.speak = { voice: "provider:voice", place: "service", name: "Our voice", languages: ["en"], state: "ready" };
  await page.route("**/api/v1/chats/*/messages", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    sent.push(route.request().postDataJSON().body);
    return route.fulfill({ status: 201, json: {} });
  });
  await page.route("**/api/v1/speech/listen*", (route) => {
    const b = route.request().postDataBuffer()!;
    sounds.push(Float32Array.from({ length: (b.length - 44) / 2 }, (_, i) => b.readInt16LE(44 + 2 * i) / 32768));
    return route.fulfill({ json: { text: "What it heard." } });
  });
});
test.afterEach(() => api.close());

/** With two channels a sound is played only when all of it is there, as an mp3 is. */
function stereo(sound: Float32Array) {
  const b = Buffer.from(wav(Float32Array.from({ length: 2 * sound.length }, (_, i) => sound[i >> 1])));
  b.writeUInt16LE(2, 22); b.writeUInt32LE(RATE * 4, 28); b.writeUInt16LE(4, 32);
  return b;
}
type Way = "while it arrives" | "when all of it is there" | "faster";

/** Opens a live conversation in a room: so much of what the page plays comes back to its microphone, so late. db null: nothing. */
async function opens(page: Page, { db, ms, way = "while it arrives" }: { db: number | null; ms: number; way?: Way }) {
  await page.route("**/api/v1/speech/say", (route) => {
    asked.push(route.request().postDataJSON().text);
    const sound = asked.length % 2 ? SPEECH : SPEECH.slice(-2.5 * RATE);
    return route.fulfill({ contentType: "audio/wav", body: way === "while it arrives" ? Buffer.from(wav(sound)) : stereo(sound) });
  });
  await withVoice(page, { hears: false, speaks: false });
  await page.addInitScript(({ gain, ms, faster }) => {
    if (faster) localStorage.setItem("ws-voice-speed", "1.25");
    const w = window as any, connect = AudioNode.prototype.connect as any, Real = AudioContext;
    w.log = [];
    w.AudioContext = class extends Real {
      constructor(...a: any[]) {
        super(...a);
        if (w.room) return;
        const plays = this.createAnalyser(), late = this.createDelay(1), back = this.createGain(), mic = this.createMediaStreamDestination(), person = this.createAnalyser();
        late.delayTime.value = ms / 1000; back.gain.value = gain;
        connect.call(plays, late); connect.call(late, back); connect.call(back, mic); connect.call(person, mic);
        w.room = { c: this, plays, person, mic };
        const piece = new Float32Array(1024), loud = (a: AnalyserNode) => { a.fftSize = 1024; a.getFloatTimeDomainData(piece); return Math.sqrt(piece.reduce((n, v) => n + v * v, 0) / 1024); };
        setInterval(() => w.log.push({ t: performance.now(), plays: loud(plays), person: loud(person), hears: !!document.querySelector("[data-hears]") }), 10);
      }
    };
    (AudioNode.prototype as any).connect = function (to: any, ...more: any[]) {
      if (to instanceof AudioDestinationNode && this.context === w.room?.c) connect.call(this, w.room.plays);
      return connect.call(this, to, ...more);
    };
    navigator.mediaDevices.getUserMedia = async () => w.room.mic.stream.clone();
    w.speaks = (sound: number[]) => {
      const { c, person } = w.room, from = c.createBufferSource();
      from.buffer = c.createBuffer(1, sound.length, 16000);
      from.buffer.copyToChannel(Float32Array.from(sound), 0);
      connect.call(from, person); from.start();
    };
  }, { gain: db === null ? 0 : 10 ** (db / 20), ms, faster: way === "faster" });
  await page.goto(api.url + "/app/");
  await page.getByRole("tab", { name: "Chat" }).first().click();
  await page.getByTestId("talk-live").click();
  await expect(state(page)).toHaveText(LISTENS);
}
const LISTENS = "Listening", SPEAKS = "Agenity speaks";
const state = (page: Page) => page.getByTestId("talk-state");
let n = 0;
const answers = (body: string) => { api.messages.push({ id: `a${++n}`, author: "Agenity", body, created_at: new Date().toISOString() } as any); api.news(); };
type Log = { t: number; plays: number; person: number; hears: boolean }[];
const log = (page: Page): Promise<Log> => page.evaluate(() => (window as any).log);
/** So many seconds the page has played something, and so often it took somebody for a person. */
const played = (l: Log) => l.filter((x) => x.plays > 0.003).length * (l.at(-1)!.t - l[0].t) / l.length / 1000;
const begins = (l: Log) => l.filter((x, i) => x.hears && !l[i - 1]?.hears).length;

/** So many seconds of what a person said are not in the sound that was sent, before and after. */
function lost(person: Float32Array, sound: Float32Array) {
  const less = (x: Float32Array) => Float32Array.from({ length: x.length >> 2 }, (_, i) => x[4 * i] + x[4 * i + 1] + x[4 * i + 2] + x[4 * i + 3]);
  const p = less(person), s = less(sound);
  let best = -Infinity, at = 0;
  for (let lag = -p.length; lag < s.length; lag++) {
    let sum = 0;
    for (let i = Math.max(0, -lag), to = Math.min(p.length, s.length - lag); i < to; i++) sum += p[i] * s[lag + i];
    if (sum > best) { best = sum; at = lag; }
  }
  return [Math.max(0, -at) / 4000, Math.max(0, at + p.length - s.length) / 4000];
}

const TWO = ["The lead of your shop has finished the page.", "You can look at it now."];
const BACK: [number | null, number][] = [[null, 0], [-30, 300], [-20, 100], [-20, 300], [-10, 100], [-10, 200], [-10, 300]];
const name = (db: number | null, ms: number) => (db === null ? "nothing comes back" : `${-db} dB less comes back after ${ms} ms`);

for (const way of ["while it arrives", "when all of it is there", "faster"] as Way[]) for (const [db, ms] of way === "while it arrives" ? BACK : [[-20, 300], [-10, 200]] as typeof BACK) {
  test(`played ${way}, ${name(db, ms)}: it does not take itself for a person`, async ({ page }) => {
    await opens(page, { db, ms, way });
    const said: string[] = [];
    for (const more of ["", " Again."]) {
      answers(TWO.join(" ") + more);
      said.push(...TWO, ...(more ? ["Again."] : []));
      await expect(state(page)).toHaveText(SPEAKS);
      await expect(state(page)).not.toHaveText(SPEAKS, { timeout: 20_000 });
      await page.waitForTimeout(3500);
    }
    const l = await log(page);
    expect.soft(begins(l), "nobody speaks").toBe(0);
    expect.soft(asked, "it reads all of it").toEqual(said);
    expect(sent).toEqual([]);
  });
}

test("people in the background do not interrupt it, and who spoke before does", async ({ page }) => {
  await opens(page, { db: null, ms: 0 });
  const speaks = (sound: Float32Array) => page.evaluate((p) => (window as any).speaks(p), [...sound]);
  await speaks(PERSON(-14));
  await expect.poll(() => sent.length, { timeout: 10_000 }).toBe(1);
  answers(TWO.join(" "));
  await expect(state(page)).toHaveText(SPEAKS);
  await page.waitForTimeout(500);
  await speaks(PERSON(-29));
  await page.waitForTimeout(2200);
  const before = begins(await log(page));
  expect(before, "only the first sentence").toBe(1);
  await expect(state(page)).toHaveText(SPEAKS);
  await speaks(PERSON(-14));
  await expect(page.locator("[data-hears]"), "the person is heard").toHaveCount(1, { timeout: 1500 });
  await expect.poll(() => sent.length, { timeout: 10_000 }).toBe(2);
});

// Without a browser, on a clock of its own: the page reads for ten seconds, some of it comes back 200 ms late, and the person has spoken before.
test.describe("who interrupts with single short words", () => {
  const PIECE = 1024, WORD = 0.24, seconds = (n: number) => Math.round(n * RATE);
  const loud = (x: Float32Array) => Math.sqrt(x.reduce((n, v) => n + v * v, 0) / x.length);
  /** When somebody was taken for a person while it reads, in seconds from its first sound, and how much of what was said before that is kept. */
  function reads(db: number | null, words: { at: number; db: number; long?: number }[], START = 6) {
    const all = new Float32Array(seconds(START + 12)), own = Float32Array.from({ length: seconds(10) }, (_, i) => SPEECH[i % SPEECH.length]);
    const says = (sound: Float32Array, at: number) => sound.forEach((v, i) => { all[seconds(at) + i] += v; });
    says(PERSON(-14), 1);
    for (const w of words) says(PERSON(w.db, w.long ?? WORD), START + w.at);
    let now = 0, open = true, soon = true, over = false;
    const heard: { at: number; from: number }[] = [];
    const is = () => now >= seconds(START) && now < seconds(START) + own.length && !over;
    const take = sentences({ pause: 2, over: is, onSentence() {}, hush: (on: boolean) => { soon = !on; },
      onStart: (kept: Float32Array[]) => { if (!is()) return; const at = now + PIECE; heard.push({ at: at / RATE - START, from: at / RATE - START - (kept.length * PIECE) / RATE }); over = true; } } as any);
    for (; now + PIECE <= all.length; now += PIECE) {
      const plays = is() && open ? own.slice(now - seconds(START), now - seconds(START) + PIECE) : new Float32Array(PIECE);
      if (db !== null) plays.forEach((v, i) => { const at = now + i + seconds(0.2); if (at < all.length) all[at] += v * 10 ** (db / 20); });
      const next = soon;
      take(all.slice(now, now + PIECE), loud(plays));
      open = next;
    }
    return heard;
  }
  const four = (at: number, db: number) => [0, 1, 2, 3].map((n) => ({ at: at + n * (WORD + 0.3), db }));
  const moments = Array.from({ length: 40 }, (_, i) => 3 + i * 0.05);

  for (const db of [null, -30, -20]) test(`${name(db, 200)}: they are heard, whenever they begin`, () => {
    for (const at of moments) {
      const [is] = reads(db, four(at, -14));
      expect(is?.at, `begun after ${at.toFixed(2)} s`).toBeLessThan(at + 1);
      expect(is.at).toBeGreaterThan(at);
      // Where the page is heard, less is kept from before: it would be written down too.
      expect(is.from, "with the first word").toBeLessThan(at + (db === -20 ? WORD : 0));
    }
  });

  // What the page hears of people farther away it takes for its own sound, and expects it to come back.
  test("they are heard, whenever they begin, also when people in the background have murmured before", () => {
    const after = moments.map((at) => reads(null, [{ at: 0.5, db: -29, long: 1.6 }, ...four(at, -14)])[0]?.at - at);
    expect(after.every((s) => s > 0 && s < 2), "each time").toBe(true);
    expect(after.filter((s) => s < 1).length, "nearly always with the second word").toBeGreaterThan(34);
  });

  test("the same words of somebody farther away do not", () => {
    for (const db of [null, -30, -20]) for (const at of moments) expect(reads(db, four(at, -29)), `${name(db, 200)}, begun after ${at.toFixed(2)} s`).toEqual([]);
  });

  test("a knock is nobody, also when a sentence was spoken just before", () => {
    for (const db of [null, -30, -20]) for (const at of moments) expect(reads(db, [{ at, db: -14, long: 0.12 }]), `${name(db, 200)}, after ${at.toFixed(2)} s`).toEqual([]);
    for (let at = 0; at < 0.6; at += 0.05) expect(reads(null, [{ at, db: -14, long: 0.12 }], 4.75), `it reads as soon as the sentence has ended, the knock comes after ${at.toFixed(2)} s`).toEqual([]);
  });

  test("the page alone is nobody", () => {
    for (const db of [null, -30, -20, -10]) expect(reads(db, []), name(db, 200)).toEqual([]);
  });
});

// What comes back with 10 dB less is as loud as the quiet person: nobody can tell those two apart.
for (const [loud, all] of [[-20, [null, -30, -20, -10]], [-28, [null, -30, -20]]] as [number, (number | null)[]][]) for (const db of all) {
  const ms = 200;
  test(`${name(db, ms)}: who speaks into it with ${loud} dB is heard, with every word`, async ({ page }) => {
    await opens(page, { db, ms });
    answers(TWO.join(" "));
    await expect(state(page)).toHaveText(SPEAKS);
    await page.waitForTimeout(2000);
    const person = PERSON(loud);
    await page.evaluate((p) => (window as any).speaks(p), [...person]);
    await page.waitForTimeout(5500);
    const l = await log(page), from = l.find((x) => x.person > 0.001)!.t, before = l.filter((x) => x.t < from);
    const quiet = l.find((x, i) => x.t > from && l.slice(i, i + 20).every((y) => y.plays < 0.0001))!.t - from;
    const missing = sounds.length ? lost(person, sounds.at(-1)!) : [NaN, NaN];
    expect.soft(begins(before)).toBe(0);
    expect.soft(quiet, "it stops soon").toBeLessThan(loud < -20 ? 1000 : 600);
    expect.soft(Math.max(...missing), "no word is lost").toBeLessThan(0.1);
    expect(sent).toEqual(["What it heard."]);
  });
}
