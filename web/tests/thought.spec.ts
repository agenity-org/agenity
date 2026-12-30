// Who thinks aloud makes pauses. In a live conversation all of it is one message, and the service that
// writes it down hears the words with those around them.
import { writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test, expect } from "@playwright/test";
import { agent, standIn } from "./stand-in";
import { MICROPHONE, silence, voice, withVoice } from "./browser-voice";
import { listenHere, sentences, wav } from "../src/lib/speech.js";

const FILE = join(tmpdir(), `agenity-thought-${process.pid}.wav`);
writeFileSync(FILE, Buffer.from(wav(Float32Array.from([...silence(1), ...voice(1.5), ...silence(1.3), ...voice(1.5), ...silence(60)]))));
const joined = (...parts: Float32Array[]) => Float32Array.from(parts.flatMap((p) => [...p]));
const turns = () => new Promise((r) => setImmediate(r));

test.use({ ...MICROPHONE, launchOptions: { args: [...MICROPHONE.launchOptions.args.slice(0, 2), `--use-file-for-fake-audio-capture=${FILE}`] } });
test("a pause to think does not cut a message in two", async ({ page }) => {
  const api = await standIn(), sent: string[] = [], heard: number[] = [];
  api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
  api.itself = {};
  api.voice.listen = api.voice.speak = { voice: "provider:voice", place: "service", name: "Our voice", languages: ["en"], state: "ready" };
  await page.route("**/api/v1/chats/*/messages", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    sent.push(route.request().postDataJSON().body);
    return route.fulfill({ status: 201, json: {} });
  });
  await page.route("**/api/v1/speech/listen*", (route) => {
    heard.push((route.request().postDataBuffer()!.length - 44) / 32000);
    return route.fulfill({ json: { text: heard.length === 1 ? "Ask the lead." : "Ask the lead of the shop about Monday." } });
  });
  await withVoice(page, { hears: false, speaks: false });
  await page.goto(api.url + "/app/");
  await page.getByTestId("talk-live").click();
  await expect.poll(() => sent, { timeout: 15_000 }).toEqual(["Ask the lead of the shop about Monday."]);
  expect(heard.length, "once after each pause").toBe(2);
  expect(heard[1], "the second time with all that was said").toBeGreaterThan(heard[0] + 2.5);
  await api.close();
});

test("an answer that waits does not cut off who has begun the next sentence", async ({ page }) => {
  const api = await standIn(), all: string[] = [];
  let asked = 0, answers = () => {};
  const told = new Promise<void>((done) => { answers = done; });
  api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
  api.voice.listen = api.voice.speak = { voice: "provider:voice", place: "service", name: "Our voice", languages: ["en"], state: "ready" };
  await page.route("**/api/v1/chats/*/messages", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    all.push(route.request().postDataJSON().body);
    return route.fulfill({ status: 201, json: {} });
  });
  await page.route("**/api/v1/speech/listen*", async (route) => { const text = `Sentence ${++asked}.`; await told; await route.fulfill({ json: { text } }).catch(() => {}); });
  await page.route("**/api/v1/speech/say", (route) => { all.push("The answer is read."); return route.fulfill({ contentType: "audio/wav", body: Buffer.from(wav(voice(1))) }); });
  await withVoice(page, { hears: false, speaks: false });
  await page.goto(api.url + "/app/");
  await page.getByTestId("talk-aloud").click(); // here a pause of 1.3 seconds ends a sentence
  await expect.poll(() => asked, { timeout: 10_000, intervals: [20] }).toBe(1);
  const state = page.getByTestId("talk-aloud-state").getByRole("status");
  await expect(state).toHaveText("You are speaking.");
  const comes = page.waitForResponse((r) => r.url().endsWith("/chats/lead/messages"));
  api.messages.push({ id: "a1", author: "lead", body: "The shop is ready.", created_at: new Date().toISOString() } as any); api.news();
  await comes;
  answers();
  await expect.poll(() => all.slice(0, 3)).toEqual(["Sentence 1.", "Sentence 2.", "The answer is read."]);
  await api.close();
});

type Call = { seconds: number; before: string | null; answer: (text: string) => void; fails: () => void };
/** listenHere() with a microphone that hears what it is given, and a service that answers when it is told to. */
async function speaks(more: object = {}) {
  const w = globalThis as any, was = { fetch: w.fetch, media: Object.getOwnPropertyDescriptor(navigator, "mediaDevices"), context: w.AudioContext, node: w.AudioWorkletNode, storage: w.localStorage };
  const said: string[] = [], calls: Call[] = [], track = { on: true, stop() { track.on = false; }, label: "" };
  let ear: any;
  Object.defineProperty(navigator, "mediaDevices", { configurable: true, value: { enumerateDevices: async () => [], getUserMedia: async () => ({ getTracks: () => [track], getAudioTracks: () => [track] }) } });
  w.localStorage ??= { getItem: () => null };
  w.AudioContext = class { audioWorklet = { addModule: async () => {} }; async resume() {} createGain() { return { gain: {}, connect() {}, disconnect() {} }; } createMediaStreamSource() { return { connect() {}, disconnect() {} }; } };
  w.AudioWorkletNode = class { port: any = {}; constructor() { ear = this; } disconnect() {} };
  w.fetch = (url: string, { body, headers }: any) => new Promise((done) => calls.push({
    seconds: Math.round((body.byteLength - 44) / 3200) / 10, before: headers["x-said-before"] ?? null,
    answer: (text) => done({ ok: true, json: async () => ({ text }) }),
    fails: () => done({ ok: false, headers: new Headers() }),
  }));
  const stop = listenHere({ language: "en", live: true, onSaid: (t: string) => said.push(t), onQuiet() {}, onTrouble(e: unknown) { throw e; }, onGone(e: unknown) { throw e; }, ...more } as any);
  while (!ear?.port.onmessage) await turns();
  return {
    said, calls, track,
    leaves: (says?: boolean | string) => stop.leave(says),
    async fails() { calls.at(-1)!.fails(); for (let i = 0; i < 20; i++) await turns(); },
    async hears(...parts: Float32Array[]) {
      const all = joined(...parts);
      for (let i = 0; i + 1024 <= all.length; i += 1024) ear.port.onmessage({ data: { piece: all.slice(i, i + 1024), own: 0 } });
      for (let i = 0; i < 20; i++) await turns();
    },
    async answers(text: string) { calls.at(-1)!.answer(text); for (let i = 0; i < 20; i++) await turns(); },
    ends() {
      stop();
      w.fetch = was.fetch; w.AudioContext = was.context; w.AudioWorkletNode = was.node;
      if (was.media) Object.defineProperty(navigator, "mediaDevices", was.media); else delete (navigator as any).mediaDevices;
    },
  };
}

test.describe("without a browser", () => {
  test.describe.configure({ mode: "serial" });

  test("the text is there when the thought ends", async () => {
    const one = await speaks();
    await one.hears(silence(1), voice(2), silence(1));
    expect(one.calls.length, "the service begins after a short pause").toBe(1);
    await one.answers("Ask the lead.");
    expect(one.said, "more can come").toEqual([]);
    await one.hears(silence(1.2));
    expect(one.said).toEqual(["Ask the lead."]);
    expect(one.calls.length, "nobody said more, so it is not heard again").toBe(1);
    one.ends();
  });

  test("who goes on while the service writes has one text of all", async () => {
    const one = await speaks();
    await one.hears(silence(1), voice(2), silence(1));
    await one.hears(voice(1), silence(1));
    await one.hears(voice(1), silence(2.2));
    expect(one.calls.length, "one call after the other").toBe(1);
    await one.answers("Ask the");
    expect(one.calls.length, "only the last of what waits").toBe(2);
    expect(one.calls[1].seconds).toBeGreaterThan(one.calls[0].seconds + 3);
    await one.answers("Ask the lead about Monday.");
    expect(one.said).toEqual(["Ask the lead about Monday."]);
    one.ends();
  });

  test("what is long enough is not heard twice, and the rest knows it", async () => {
    const one = await speaks();
    await one.hears(silence(1), voice(11), silence(1));
    await one.answers("Zeig ihm die Übersicht");
    await one.hears(voice(2), silence(1));
    expect(one.calls[1].seconds, "only what is new").toBeLessThan(4);
    expect(decodeURIComponent(one.calls[1].before!)).toBe("Zeig ihm die Übersicht");
    await one.answers("vom Mon");
    await one.hears(voice(1), silence(1));
    expect(one.calls[2].seconds, "the new part again with its rest").toBeGreaterThan(one.calls[1].seconds + 1.5);
    expect(decodeURIComponent(one.calls[2].before!), "not its own words").toBe("Zeig ihm die Übersicht");
    await one.answers("vom Montag.");
    await one.hears(silence(1.2));
    expect(one.said).toEqual(["Zeig ihm die Übersicht vom Montag."]);
    await one.hears(voice(2), silence(1));
    expect(one.calls[3].before, "the next thought begins anew").toBe(null);
    one.ends();
  });

  test("who goes on after the service failed in a pause has said all of it", async () => {
    const one = await speaks();
    await one.hears(silence(1), voice(2), silence(1));
    await one.fails();
    await one.hears(voice(1), silence(1));
    expect(one.calls[1].seconds, "all that was said").toBeGreaterThan(one.calls[0].seconds + 1);
    await one.fails();
    await one.hears(silence(1.2));
    expect(one.calls.length, "at the end once more").toBe(3);
    await one.answers("Ask the lead about Monday.");
    expect(one.said).toEqual(["Ask the lead about Monday."]);
    one.ends();
  });

  test("when the microphone goes off, what is finished is still written down and nothing else", async () => {
    const states: string[] = [], one = await speaks({ live: false, onState: (s: string) => states.push(s) });
    await one.hears(silence(1), voice(2), silence(2), voice(1));
    expect(states.at(-1)).toBe("hears");
    const before = states.length;
    one.leaves();
    expect(one.track.on, "at once").toBe(false);
    await one.answers("Ask the lead.");
    expect([one.said, one.calls.length]).toEqual([["Ask the lead."], 1]);
    expect(states.length, "nobody listens any more").toBe(before);
    one.ends();
  });

  test("what was said before the end counts, in the pause and in the middle of a word", async () => {
    const one = await speaks();
    await one.hears(silence(1), voice(2), silence(1.5));
    one.leaves(true);
    expect(one.track.on, "at once").toBe(false);
    await one.answers("Ask the lead.");
    expect([one.said, one.calls.length], "nobody said more, so it is not heard again").toEqual([["Ask the lead."], 1]);
    one.ends();
    const two = await speaks();
    await two.hears(silence(1), voice(2));
    two.leaves(true);
    await turns();
    await two.answers("Ask the");
    expect([two.said, two.calls.length]).toEqual([["Ask the"], 1]);
    expect(two.calls[0].seconds).toBeGreaterThan(1.9);
    two.ends();
    const none = await speaks();
    await none.hears(silence(3));
    none.leaves(true);
    expect(none.calls, "nobody has said anything").toEqual([]);
    none.ends();
  });

  test("who turns the microphone off had finished, or was in the middle of it", async () => {
    const how = async (...parts: Float32Array[]) => {
      const heard: unknown[] = [], one = await speaks({ onSaid: (...all: unknown[]) => heard.push(all) });
      await one.hears(silence(1), ...parts);
      one.leaves("aside");
      await turns();
      await one.answers("Ask the lead.");
      await one.answers("Ask the lead."); // the click is heard too, in a call of its own
      one.ends();
      return heard;
    };
    expect(await how(voice(2), silence(1))).toEqual([["Ask the lead.", true, ""]]);
    expect(await how(voice(2), silence(0.6), voice(0.1)), "the click is no word").toEqual([["Ask the lead.", true, ""]]);
    expect(await how(voice(2)), "in the middle of it").toEqual([["Ask the lead.", true, "aside"]]);
    expect(await how(voice(1.75), silence(0.2)), "between two words").toEqual([["Ask the lead.", true, "aside"]]);
  });

  // People in the next room, a street, a television: louder and quieter all the time, and far below who speaks here.
  const room = (seconds: number, loud: number) => voice(seconds, loud).map((v, i) => v * (1 + 0.6 * Math.sin(i / 3000)) + loud * 0.2 * Math.sin(i / 5));

  test("a room that is never even does not hold a sentence open, and no answer waits for it", async () => {
    const states: string[] = [], one = await speaks({ onState: (s: string) => states.push(s) }), beside = room(2, 0.02);
    await one.hears(beside, voice(2).map((v, i) => v + beside[i]));
    expect(states.at(-1)).toBe("hears");
    await one.hears(room(2.5, 0.02));
    for (let i = 0; i < 3; i++) await one.answers("Ask the lead.");
    expect(one.said, "two seconds after the last word").toEqual(["Ask the lead."]);
    states.length = 0;
    await one.hears(room(10, 0.02));
    expect(states, "nobody here speaks").not.toContain("hears");
    await one.hears(voice(2));
    expect(states.at(-1), "and now somebody does").toBe("hears");
    one.ends();
  });

  test("who goes on more quietly is still heard", async () => {
    const one = await speaks();
    await one.hears(silence(1), voice(2), silence(2.5));
    await one.answers("Ask the lead.");
    await one.hears(silence(3), voice(2, 0.3 / 5), silence(2.5));
    await one.answers("And the shop.");
    expect(one.said).toEqual(["Ask the lead.", "And the shop."]);
    one.ends();
  });

  test("a minute without a word ends nothing while something is read", async () => {
    const minutes: (() => void)[] = [], was = globalThis.setTimeout;
    let reads = true, quiet = 0;
    globalThis.setTimeout = ((f: () => void, ms: number) => (ms === 60000 ? minutes.push(f) : was(f, ms))) as any;
    try {
      const one = await speaks({ over: () => reads, onQuiet: () => quiet++ });
      minutes.at(-1)!();
      expect(quiet).toBe(0);
      reads = false;
      minutes.at(-1)!();
      expect(quiet).toBe(1);
      one.ends();
    } finally { globalThis.setTimeout = was; }
  });

  test("a click is not sent", async () => {
    const one = await speaks();
    await one.hears(silence(1), voice(0.1), silence(3));
    expect(one.calls).toEqual([]);
    one.ends();
  });

  test("another writer has its sentences as before", async () => {
    const given: number[] = [], one = await speaks({ writer: { sentence: () => ({ add() {}, drop() {}, end: async (s: Float32Array) => { given.push(s.length); return "A sentence."; } }) } });
    await one.hears(silence(1), voice(2), silence(1), voice(2), silence(1));
    expect(one.said).toEqual(["A sentence.", "A sentence."]);
    expect(given.length).toBe(2);
    one.ends();
  });
});

test("a sound so far comes once for each pause", () => {
  const far: number[] = [], all: number[] = [];
  const take = sentences({ pause: 2, onStart() {}, onSoFar: (s: Float32Array) => far.push(s.length), onSentence: (s: Float32Array | null) => all.push(s!.length) });
  const x = joined(silence(1), voice(1), silence(1.2), voice(1), silence(0.4), voice(1), silence(2.5));
  for (let i = 0; i + 1024 <= x.length; i += 1024) take(x.slice(i, i + 1024));
  expect(far.length).toBe(2);
  expect(all, "the whole is what was there after the last pause").toEqual([far[1]]);
});
