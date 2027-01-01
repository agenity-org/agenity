// A voice is heard while its sound still arrives (src/lib/arriving.js). The stand-in for the service sends a tone, part by
// part, and a tape on the page's own loudspeaker tells what a person hears: when, how loud, without a hole and without a click.
import { test, expect, type Page } from "@playwright/test";
import type { ServerResponse } from "node:http";
import { agent, standIn, type StandIn } from "./stand-in";
import { MICROPHONE, withVoice } from "./browser-voice";
import { headOf, louder, rateChange, restOf } from "../src/lib/arriving.js";
import { show } from './page';

const TONE = 440, LOUD = 0.03; // so quiet that the page plays it more than four times louder
const secondsFor = (text: string) => text.length / 16; // as fast as the natural voice speaks
const tone = (seconds: number, rate: number, loud = LOUD) => Float32Array.from({ length: Math.round(seconds * rate) }, (_, i) => loud * Math.sin((2 * Math.PI * TONE * i) / rate));
const later = (ms: number) => new Promise((done) => setTimeout(done, ms));

/** The head of a WAV as somebody writes it who does not know yet how long the sound becomes. */
function head(rate: number, { size = 0xffffffff, bits = 16, more = 0 } = {}) {
  const b = Buffer.alloc(44 + more);
  b.write("RIFF", 0); b.writeUInt32LE(0xffffffff, 4); b.write("WAVEfmt ", 8); b.writeUInt32LE(16, 16); b.writeUInt16LE(1, 20); b.writeUInt16LE(1, 22);
  b.writeUInt32LE(rate, 24); b.writeUInt32LE((rate * bits) / 8, 28); b.writeUInt16LE(bits / 8, 32); b.writeUInt16LE(bits, 34);
  if (more) { b.write("LIST", 36); b.writeUInt32LE(more - 8, 40); }
  b.write("data", 36 + more); b.writeUInt32LE(size, 40 + more);
  return b;
}
const bytes = (sound: Float32Array) => { const b = Buffer.alloc(sound.length * 2); sound.forEach((v, i) => b.writeInt16LE(Math.round(v * 32767), i * 2)); return b; };

type How = { after?: number; pace?: number; rate?: number; loud?: number; breaks?: number; stalls?: number; sound?: (text: string, rate: number) => Float32Array };
type Call = { text: string; at: number; ended: number };
let api: StandIn;
let calls: Call[];

test.use(MICROPHONE);
test.beforeEach(async () => { api = await standIn(); api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })]; api.itself = {}; calls = []; });
test.afterEach(() => api.close());

/** The service: its first sound comes after so many ms, then so many seconds of speech in each second. After `breaks` seconds of speech the line breaks, after `stalls` nothing more comes. */
function speaks(how: How | ((call: number) => How)) {
  api.voice.speak = { voice: "provider:voice", place: "service", name: "Our voice", languages: ["en"], state: "ready" };
  api.says = async (text: string, res: ServerResponse) => {
    const call = { text, at: Date.now(), ended: 0 };
    const { after = 400, pace = 2, rate = 44100, loud, breaks = Infinity, stalls = Infinity, sound = (t, r) => tone(secondsFor(t), r, loud) } = typeof how === "function" ? how(calls.push(call)) : (calls.push(call), how);
    res.on("close", () => { call.ended = Date.now(); });
    await later(after);
    const all = Buffer.concat([head(rate), bytes(sound(text, rate))]);
    res.writeHead(200, { "content-type": "audio/wav" });
    const from = Date.now();
    for (let sent = 0; sent < all.length && !call.ended; await later(50)) {
      const made = pace * ((Date.now() - from) / 1000 + 0.05);
      if (made > breaks) return res.destroy();
      const until = Math.min(all.length, Math.round(Math.min(made, stalls) * rate * 2) + 1); // a sample can come in two halves
      if (until > sent) res.write(all.subarray(sent, until));
      sent = Math.max(sent, until);
    }
    res.end();
  };
}

/** What a person hears: the samples in blocks of 2048 and the time of each by the clock of the sound, and the parts that the page has placed. */
type Tape = { parts: Float32Array[]; at: number[]; placed: { source: unknown; at: number; late: number }[]; rate: number; from: number };
/** Opens a live conversation, with a tape on what the page plays. */
async function opens(page: Page) {
  await withVoice(page);
  await page.addInitScript(() => {
    navigator.mediaDevices.getUserMedia = async () => new AudioContext().createMediaStreamDestination().stream;
    const w = window as any, connect = AudioNode.prototype.connect as any, tapes = new WeakMap<BaseAudioContext, { into: GainNode; mine: Tape }>();
    const code = `registerProcessor("tape", class extends AudioWorkletProcessor {
      all = new Float32Array(2048); n = 0; at = 0; // its clock is now and then 128 samples behind for a moment, never ahead
      process([input]) { this.at = Math.max(this.n && this.at, currentFrame - this.n); this.all.set(input[0] ?? new Float32Array(128), this.n); this.n += 128;
        if (this.n === 2048) { this.port.postMessage({ all: this.all.slice(), at: this.at }); this.n = 0; } return true; } });`;
    w.tapes = []; // one for each context: the microphone has its own
    const Real = AudioContext;
    w.AudioContext = class extends Real {
      constructor(...a: any[]) {
        super(...a);
        const into = this.createGain();
        const mine: Tape = { parts: [], at: [], placed: [], rate: this.sampleRate, from: Infinity };
        tapes.set(this, { into, mine });
        this.audioWorklet?.addModule(URL.createObjectURL(new Blob([code], { type: "text/javascript" }))).then(() => {
          const tape = new AudioWorkletNode(this, "tape", { channelCount: 1, channelCountMode: "explicit" });
          w.tapes.push(mine);
          // from: when the first sample was heard, by the clock. A message can come late, never early.
          tape.port.onmessage = ({ data }) => { mine.parts.push(data.all); mine.at.push(data.at); mine.from = Math.min(mine.from, Date.now() - (mine.parts.length * 2048 * 1000) / mine.rate); };
          connect.call(into, tape); connect.call(tape, this.destination);
        });
      }
    };
    (AudioNode.prototype as any).connect = function (to: any, ...more: any[]) {
      if (to instanceof AudioDestinationNode && tapes.has(this.context)) connect.call(this, tapes.get(this.context)!.into);
      return connect.call(this, to, ...more);
    };
    // Where the page places each part, and how late it can have been with that. One that it takes back is no part.
    const player = AudioBufferSourceNode.prototype as any, { start, stop } = player;
    player.start = function (when = 0, ...more: any[]) {
      start.call(this, when, ...more);
      tapes.get(this.context)?.mine.placed.push({ source: this, at: Math.round(when * this.context.sampleRate), late: Math.round((this.context.currentTime - when) * this.context.sampleRate) });
    };
    player.stop = function (...a: any[]) {
      const mine = tapes.get(this.context)?.mine;
      if (mine) mine.placed = mine.placed.filter((p) => p.source !== this);
      return stop.apply(this, a);
    };
  });
  await page.goto(api.url + "/app/#chat");
  await show(page, 'Chat');
  await page.getByTestId("talk-live").click();
  await expect(state(page)).toHaveText(LISTENS);
  await expect.poll(() => page.evaluate(() => (window as any).tapes.some((t: any) => t.parts.length > 3))).toBe(true);
}
const LISTENS = "Listening", SPEAKS = "Agenity speaks", INSTEAD = "Our voice does not answer, so your browser reads now.";
const state = (page: Page) => page.getByTestId("talk-state");
const read = (page: Page) => page.evaluate(() => (window as any).read);
/** Agenity answers. Returns when, on the clock. */
const answers = (body: string) => { api.messages.push({ id: "a" + body, author: "Agenity", body, created_at: new Date().toISOString() } as any); api.news(); return Date.now(); };

/** What a person has heard: from when to when on the clock, the holes in it in seconds, the hardest click and where it lies, and how loud each tenth of a second was. */
async function heard(page: Page) {
  await page.waitForTimeout(150); // the last of it comes to the tape
  const tapes = await page.evaluate(() => ((window as any).tapes as Tape[]).map((t) => ({ all: t.parts.flatMap((p) => [...p]), rate: t.rate, began: t.from, at: t.at, placed: t.placed.map(({ at, late }) => ({ at, late })) })));
  const { all, rate, began, at, placed } = tapes.find((t) => t.all.some((v) => Math.abs(v) > 0.005))!;
  const from = all.findIndex((v) => Math.abs(v) > 0.005), to = all.findLastIndex((v) => Math.abs(v) > 0.005);
  const lost = at.flatMap((v, i) => (i * 2048 > from && i * 2048 <= to && v !== at[i - 1] + 2048 ? [`${v - at[i - 1] - 2048} samples before ${((i * 2048 - from) / rate).toFixed(3)} s`] : []));
  expect(lost, "the tape has every sample of the sound, or it hears clicks that nobody else does").toEqual([]);
  const holes: number[] = [];
  let click = 0, hardest = from, quiet = 0;
  const turn = 2 * Math.cos((2 * Math.PI * TONE) / rate), edge = Math.round(rate * 0.012);
  for (let i = from; i <= to; i++) {
    if (Math.abs(all[i]) > 0.002) { if (quiet > rate * 0.003) holes.push(quiet / rate); quiet = 0; } else quiet++;
    const off = i > from + edge && i < to - edge ? Math.abs(all[i + 1] - turn * all[i] + all[i - 1]) : 0; // 0 in a tone that nothing disturbs
    if (off > click) [click, hardest] = [off, i];
  }
  const time = at[hardest >> 11] + (hardest % 2048), near = placed.reduce((n, p, i) => (Math.abs(p.at - time) < Math.abs(placed[n].at - time) ? i : n), 0), beside = placed.length ? `${time - placed[near].at} samples from where part ${near + 1} of ${placed.length} begins, ` : "";
  const late = placed.flatMap((p, i) => (p.late > 0 ? [`part ${i + 1} by ${p.late}`] : []));
  const where = `the hardest click is ${((hardest - from) / rate).toFixed(3)} s after the first sound, ${beside}between ${all.slice(hardest - 1, hardest + 2).map((v) => v.toFixed(4)).join(", ")}; placed too late, in samples: ${late.join(", ") || "none"}`;
  const loud: number[] = [], tenth = Math.round(rate / 10);
  for (let i = from + edge; i + tenth < to - edge; i += tenth) loud.push(Math.sqrt(all.slice(i, i + tenth).reduce((n, v) => n + v * v, 0) / tenth));
  return { from: began + (from / rate) * 1000, seconds: (to - from) / rate, holes, click, where, loud };
}

const ANSWER = "The new page of your shop is ready to look at it now."; // 3.3 s
/** How soon after an answer its first sound is heard, in ms. A full computer is late now and then: when it was, Agenity answers up to twice more, and the best counts. */
async function soonest(page: Page, first: number, most: number) {
  for (const other of ["blue", "old"]) {
    if (first < most) break;
    const at = answers(ANSWER.replace("new", other));
    await expect(state(page)).toHaveText(SPEAKS);
    await expect(state(page)).toHaveText(LISTENS, { timeout: 8000 });
    await page.waitForTimeout(150); // the last of it comes to the tape
    first = Math.min(first, await page.evaluate((at) => {
      const t = ((window as any).tapes as Tape[]).find((t) => t.parts.some((p) => p.some((v) => Math.abs(v) > 0.005)))!, clock = (i: number) => t.from + (i / t.rate) * 1000;
      return clock(t.parts.flatMap((p) => [...p]).findIndex((v, i) => Math.abs(v) > 0.005 && clock(i) > at)) - at;
    }, at));
  }
  return first;
}
for (const rate of [44100, 24000]) {
  test(`the first word is heard while the rest is still made, without a hole and without a click, at ${rate} Hz`, async ({ page }) => {
    speaks({ rate });
    await opens(page);
    const at = answers(ANSWER);
    await expect(state(page)).toHaveText(SPEAKS);
    const done = calls[0].ended;
    await expect(state(page)).toHaveText(LISTENS);
    const h = await heard(page);
    expect(done, "the service is still at work").toBe(0);
    expect(h.holes).toEqual([]);
    expect(h.click, h.where).toBeLessThan(0.002);
    expect(h.seconds, "all of it, at its own speed").toBeCloseTo(secondsFor(ANSWER), 1);
    expect(Math.min(...h.loud), "a quiet voice is played louder, from the first word").toBeCloseTo(0.1, 2);
    expect(Math.max(...h.loud)).toBeCloseTo(0.1, 2);
    expect(await soonest(page, h.from - at, 1000), "the service needs 400 ms for its first sound, and 2000 ms for all of it").toBeLessThan(1000);
    expect(await read(page)).toEqual([]);
  });
}

for (const pace of [0.8, 1, 8]) {
  test(`a sound that comes ${pace} times as fast as one hears it does not stutter`, async ({ page }) => {
    speaks({ pace });
    await opens(page);
    const at = answers(ANSWER);
    await expect(state(page)).toHaveText(SPEAKS);
    await expect(state(page)).toHaveText(LISTENS, { timeout: 8000 });
    const h = await heard(page);
    expect(h.holes).toEqual([]);
    expect(h.click, h.where).toBeLessThan(0.002);
    expect(h.seconds).toBeCloseTo(secondsFor(ANSWER), 1);
    const most = 400 + (secondsFor(ANSWER) / pace) * 1000 + (pace > 2 ? 400 : -700);
    expect(await soonest(page, h.from - at, most), "sooner than all of it is there").toBeLessThan(most);
  });
}

/** A page that has something else to do just when it wants to place a part, until the time of that part is over. */
const busy = (page: Page, part: number) => page.addInitScript((part) => {
  const player = AudioBufferSourceNode.prototype as any, start = player.start;
  let n = 0;
  player.start = function (when: number) { if (++n === part) while (this.context.currentTime < when + 0.01); start.call(this, when); };
}, part);

test("a page that is busy when the sound begins does not play its first part into the second one", async ({ page }) => {
  speaks({});
  await busy(page, 1);
  await opens(page);
  answers(ANSWER);
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(state(page)).toHaveText(LISTENS, { timeout: 8000 });
  const h = await heard(page);
  expect(h.click, h.where).toBeLessThan(0.002);
  expect(h.holes).toEqual([]);
  expect(h.seconds).toBeCloseTo(secondsFor(ANSWER), 1);
});

test("a part for which it is too late begins when the last one has ended", async ({ page }) => {
  speaks({ pace: 1 });
  await busy(page, 3);
  await opens(page);
  answers(ANSWER);
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(state(page)).toHaveText(LISTENS, { timeout: 10_000 });
  const h = await heard(page);
  expect(h.holes).toHaveLength(1);
  expect(h.click, `it fades where it has to stop; ${h.where}`).toBeLessThan(0.02);
  expect(h.seconds - h.holes[0], "not a word is lost").toBeCloseTo(secondsFor(ANSWER), 1);
});

test("the tape hears a part that is one sample beside its place, and says which one", async ({ page }) => {
  speaks({ pace: 8 });
  await page.addInitScript(() => {
    const player = AudioBufferSourceNode.prototype as any, { start, stop } = player;
    let n = 0; // a part for which it was too late is taken back and placed once more
    player.start = function (when: number) { start.call(this, ++n === 3 ? when + 1 / this.context.sampleRate : when); };
    player.stop = function (...a: any[]) { n--; return stop.apply(this, a); };
  });
  await opens(page);
  answers(ANSWER);
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(state(page)).toHaveText(LISTENS, { timeout: 8000 });
  const h = await heard(page);
  expect(h.click).toBeGreaterThan(0.004);
  expect(h.where).toMatch(/ [01] samples from where part [34] of /);
});

test("one call at a time, and the pause between two sentences stays short", async ({ page }) => {
  speaks({});
  await opens(page);
  answers("Your shop is ready now, as you wished. You can look at it whenever you want. Shall I tell the lead?");
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(state(page)).toHaveText(LISTENS, { timeout: 12_000 });
  expect(calls).toHaveLength(3);
  for (const i of [1, 2]) expect(calls[i].at, "after the last one was done").toBeGreaterThanOrEqual(calls[i - 1].ended - 20);
  const h = await heard(page);
  expect(h.holes).toHaveLength(2);
  expect(Math.max(...h.holes)).toBeLessThan(0.25);
});

test("a voice that becomes louder is not cut off, and does not jump", async ({ page }) => {
  // Quiet for a second, then nine times louder: played as the first second asks for, it would be far too loud for a speaker.
  speaks({ sound: (_, rate) => tone(4, rate).map((v, i) => v * Math.min(9, Math.max(1, 1 + ((i / rate - 1) / 0.3) * 8))) });
  await opens(page);
  answers(ANSWER);
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(state(page)).toHaveText(LISTENS, { timeout: 8000 });
  const h = await heard(page);
  expect(h.loud[2]).toBeCloseTo(0.1, 2);
  expect(Math.max(...h.loud) * Math.SQRT2, "what a speaker can do is 1").toBeLessThan(0.96);
  expect(h.holes).toEqual([]);
  expect(h.click, h.where).toBeLessThan(0.01);
});

test("where the line breaks in the middle the browser reads the rest, and no word twice", async ({ page }) => {
  speaks({ breaks: 1.5 });
  await opens(page);
  answers(`${ANSWER} Shall I tell the lead?`);
  await expect.poll(() => read(page)).toHaveLength(1);
  const h = await heard(page), [rest] = await read(page), seconds = secondsFor(ANSWER.slice(0, ANSWER.lastIndexOf(rest)));
  expect(ANSWER.endsWith(" " + rest), rest).toBe(true);
  expect(h.seconds, "what has come was heard").toBeGreaterThan(1.2);
  expect(seconds, "nothing twice").toBeGreaterThanOrEqual(h.seconds);
  expect(seconds - h.seconds, "two or three words at most are missing").toBeLessThan(1);
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(page.getByTestId("talk-line")).toHaveText(INSTEAD);
  await page.evaluate(() => (window as any).speechSynthesis.ends());
  await expect.poll(() => read(page)).toEqual([rest, "Shall I tell the lead?"]);
  expect(calls).toHaveLength(1);
});

test("a voice that falls silent in the middle is given up after five seconds, and is not said to speak meanwhile", async ({ page }) => {
  speaks({ stalls: 1.5 });
  await opens(page);
  answers(`${ANSWER} Shall I tell the lead?`);
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(state(page)).toHaveText("Agenity is about to speak");
  const at = Date.now();
  await expect.poll(() => read(page), { timeout: 8000, intervals: [50] }).toHaveLength(1);
  expect(Date.now() - at).toBeGreaterThan(3500);
  expect(Date.now() - at).toBeLessThan(6000);
  await expect.poll(() => calls[0].ended, "nobody waits for it any more").toBeGreaterThan(0);
  const [rest] = await read(page);
  expect(ANSWER.endsWith(" " + rest)).toBe(true);
  await page.evaluate(() => (window as any).speechSynthesis.ends());
  await expect.poll(() => read(page)).toEqual([rest, "Shall I tell the lead?"]);
  expect(calls, "nor does anybody ask it for more").toHaveLength(1);
});

test("where a page may play nothing before a click the browser reads all of it, and the service is free", async ({ page }) => {
  speaks({ pace: 1 });
  await opens(page);
  await page.evaluate(() => {
    Object.defineProperty(AudioContext.prototype, "state", { get: () => "suspended" });
    AudioContext.prototype.resume = () => new Promise(() => {});
  });
  answers(ANSWER);
  await expect.poll(() => read(page)).toEqual([ANSWER]);
  await expect.poll(() => calls[0].ended).toBeGreaterThan(0);
  expect(calls[0].ended - calls[0].at, "before all of it was made").toBeLessThan(400 + secondsFor(ANSWER) * 1000);
});

test("a hole in what comes is one pause, not a stutter", async ({ page }) => {
  // The sound of the first second comes twice as fast, the next one after a pause of 1.5 s.
  speaks({});
  const steady = api.says!;
  api.says = async (text, res) => {
    const write = res.write.bind(res) as any, from = Date.now(), kept: Buffer[] = [];
    let sent = 0;
    const end = res.end.bind(res) as any;
    const out = () => { while (kept.length) write(kept.shift()); };
    res.write = ((b: Buffer) => { sent += b.length; if (sent > 88200 && Date.now() - from < 2600) kept.push(b); else { out(); write(b); } return true; }) as any;
    res.end = (async () => { await later(Math.max(0, 2600 - (Date.now() - from))); out(); end(); }) as any;
    return steady(text, res);
  };
  await opens(page);
  answers(ANSWER);
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(state(page)).toHaveText(LISTENS, { timeout: 10_000 });
  const h = await heard(page);
  expect(h.holes).toHaveLength(1);
  expect(h.click, `it fades where it has to stop; ${h.where}`).toBeLessThan(0.02);
  expect(h.seconds - h.holes[0], "not a word is lost").toBeCloseTo(secondsFor(ANSWER), 1);
  expect(await read(page)).toEqual([]);
});

test("who interrupts is not spoken over, and the service is free at once", async ({ page }) => {
  speaks({ pace: 1 });
  await opens(page);
  answers(ANSWER);
  await expect(state(page)).toHaveText(SPEAKS);
  await page.waitForTimeout(300);
  await page.getByRole("button", { name: "Stop reading" }).click();
  const at = Date.now();
  await expect(state(page)).toHaveText(LISTENS);
  await expect.poll(() => calls[0].ended).toBeGreaterThan(0);
  await page.waitForTimeout(700);
  const h = await heard(page);
  expect(h.from + h.seconds * 1000 - at, "it is quiet at once").toBeLessThan(150);
  expect(await read(page)).toEqual([]);
});

test("who wants it faster hears all of it faster, also when the voice does not say how long it is", async ({ page }) => {
  speaks({ pace: 8 });
  await page.addInitScript(() => {
    const w = window as any, play = HTMLMediaElement.prototype.play;
    localStorage.setItem("ws-voice-speed", "1.25"); w.played = [];
    HTMLMediaElement.prototype.play = function () { w.played.push([this.playbackRate, this.preservesPitch]); return play.call(this); };
  });
  await opens(page);
  answers(ANSWER);
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(state(page)).toHaveText(LISTENS, { timeout: 8000 });
  expect(await page.evaluate(() => (window as any).played)).toEqual([[1.25, true]]);
  const h = await heard(page);
  expect(h.seconds).toBeGreaterThan(secondsFor(ANSWER) / 1.25 - 0.2);
  expect(h.seconds).toBeLessThan(secondsFor(ANSWER) / 1.25 + 0.2);
});

test("the head of a WAV says whether it can be played while it arrives", () => {
  const b = (x: Buffer) => new Uint8Array(x);
  expect(headOf(b(head(44100)))).toEqual({ at: 44, rate: 44100, size: 0xffffffff });
  expect(headOf(b(head(24000, { size: 0 })))).toEqual({ at: 44, rate: 24000, size: Infinity });
  expect(headOf(b(head(24000, { more: 26, size: 100 })))).toEqual({ at: 70, rate: 24000, size: 100 });
  for (const n of [0, 5, 12, 30, 43]) expect(headOf(b(head(44100)).subarray(0, n)), `${n} bytes are too few`).toBe(null);
  expect(headOf(b(head(44100, { bits: 24 }))), "another form").toBe(false);
  expect(headOf(b(Buffer.from("ID3 and an mp3")))).toBe(false);
  expect(headOf(new Uint8Array(5000).fill(1))).toBe(false);
});

test("a sound that comes in parts gets another rate as if it were in one piece", () => {
  for (const [from, to] of [[44100, 48000], [24000, 48000], [48000, 44100], [24000, 44100], [44100, 44100]]) {
    const all = tone(1, from, 0.5), change = rateChange(from, to), made: number[] = [];
    for (let at = 0, n = 1; at < all.length; at += n, n = (n * 7) % 3001) made.push(...change(all.subarray(at, at + n)));
    made.push(...change());
    expect(Math.abs(made.length - to), `${from} to ${to}`).toBeLessThan(2);
    const right = tone(1, to, 0.5), off = made.slice(100, to - 100).reduce((most, v, i) => Math.max(most, Math.abs(v - right[i + 100])), 0);
    expect(off, `${from} to ${to}: 60 dB below it`).toBeLessThan(0.0005);
  }
});

test("what is left of a text begins with a word that nobody has heard", () => {
  expect(restOf(ANSWER, 0.5)).toBe("of your shop is ready to look at it now.");
  expect(restOf(ANSWER, 3)).toBe("");
  const so = { peak: 0, sum: 0, n: 0 };
  expect([louder(tone(1, 16000, 0.03), so), louder(tone(1, 16000, 0.3), so)].map((v) => Math.round(v * 10) / 10), "it learns how loud a voice is").toEqual([4.6, 1]);
});
