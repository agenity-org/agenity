// Who thinks aloud makes pauses. In a live conversation all of it is one message, and the service that
// writes it down hears the words with those around them.
import { writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test, expect, type Page } from "@playwright/test";
import { agent, standIn } from "./stand-in";
import { MICROPHONE, numbered, silence, voice, withVoice } from "./browser-voice";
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
    return route.fulfill({ status: 201, json: { id: route.request().postDataJSON().id } });
  });
  await page.route("**/api/v1/speech/listen*", (route) => {
    const seconds = (route.request().postDataBuffer()!.length - 44) / 32000;
    heard.push(seconds);
    return route.fulfill({ json: { text: seconds < 1.6 ? "Ask the" : seconds < 3.5 ? "Ask the lead." : "Ask the lead of the shop about Monday." } });
  });
  await withVoice(page, { hears: false, speaks: false });
  await page.goto(api.url + "/app/#chat");
  await page.getByTestId("talk-live").click();
  await expect.poll(() => sent, { timeout: 15_000 }).toEqual(["Ask the lead of the shop about Monday."]);
  expect(heard.length, "about once in a second").toBeLessThan(8);
  expect(heard.at(-1), "the last time with all that was said").toBeGreaterThan(4.3);
  await api.close();
});

/** The microphone of the page hears somebody in these seconds, in a room so many dB below them that is never quiet, from the moment it is opened. */
const speaksIn = (page: Page, parts: [from: number, to: number][], room: number) => page.addInitScript(([parts, room]) => {
  navigator.mediaDevices.getUserMedia = async () => {
    const c = new AudioContext(), b = c.createBuffer(1, 16000 * 40, 16000), x = b.getChannelData(0), loud = 0.17 * 10 ** (room / 20);
    for (let i = 0; i < x.length; i++) {
      const t = i / 16000, tone = [1, 2, 3, 4, 5, 6].reduce((n, h) => n + Math.sin(2 * Math.PI * 140 * h * t) / h, 0);
      x[i] = loud * (1 + 0.5 * Math.sin(2 * t)) * Math.sqrt(3) * (Math.random() * 2 - 1) + (parts.some(([from, to]) => t >= from && t < to) ? 0.3 * tone * Math.max(0.05, Math.sin(20 * t)) : 0);
    }
    const from = c.createBufferSource(), to = c.createMediaStreamDestination();
    from.buffer = b; from.connect(to); from.start();
    (window as any).heard = () => c.currentTime; // so many seconds of it by now
    return to.stream;
  };
}, [parts, room] as const);

for (const room of [-20, -13]) {
  test(`what a person says stands in the chat while they speak, and goes out when no new word comes, in a room ${-room} dB below them`, async ({ page }) => {
    const api = await standIn(), sent: { body: string; at: number }[] = [], textOf = numbered();
    api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
    api.itself = {};
    api.voice.listen = { voice: "provider:voice", place: "service", name: "Our voice", languages: ["en"], state: "ready" };
    await page.route("**/api/v1/chats/*/messages", (route) => {
      if (route.request().method() === "POST") sent.push({ body: route.request().postDataJSON().body, at: Date.now() });
      return route.fallback();
    });
    await page.addInitScript(() => {
      const w = window as any, fetches = w.fetch;
      let open = 0;
      // How much of the microphone was heard when the first words stood there, without what the stand-in took longer than its 0.9 s on a full computer.
      new MutationObserver((_, all) => { if (document.querySelector('[data-testid=saying] .bubble')?.textContent?.includes("Ask")) { w.stood = w.heard() - (w.took / 1000 - 0.9); all.disconnect(); } }).observe(document, { subtree: true, childList: true, characterData: true });
      w.most = 0; // so many calls at a time
      w.fetch = async (...all: any[]) => {
        if (!String(all[0]).includes("/speech/listen")) return fetches(...all);
        const from = performance.now();
        w.most = Math.max(w.most, ++open);
        try { return await fetches(...all); } finally { open--; w.took = performance.now() - from; }
      };
    });
    await page.route("**/api/v1/speech/listen*", async (route) => {
      const sound = route.request().postDataBuffer()!, seconds = (sound.length - 44) / 32000, first = textOf(sound) === "Sentence 1.";
      await new Promise((r) => setTimeout(r, 900));
      // They speak for 2 seconds, think for 1.5 and speak for 1.5 more. Then only the room is heard.
      const text = !first ? "" : seconds < 1.5 ? "Ask" : seconds < 2.4 ? "Ask the" : seconds < 4.4 ? "Ask the lead" : "Ask the lead about Monday.";
      await route.fulfill({ json: { text } }).catch(() => {});
    });
    await withVoice(page, { hears: false, speaks: false });
    await speaksIn(page, [[1, 3], [4.5, 6]], room);
    await page.goto(api.url + "/app/#chat");
    await page.getByTestId("talk-live").click();
    const saying = page.getByTestId("saying").locator(".bubble"), messages = page.getByTestId("message").filter({ hasText: "Ask the lead" });
    await expect(saying).toContainText("Ask");
    const heard = () => page.evaluate(() => (window as any).heard());
    expect(await page.evaluate(() => (window as any).stood), "while they speak").toBeLessThan(3);
    await expect(saying).toHaveText("Ask the lead about Monday.", { timeout: 9000 });
    expect(sent, "who thinks is not cut").toEqual([]);
    const place = await saying.boundingBox();
    await expect(messages).toHaveCount(1, { timeout: 9000 });
    await expect(messages.locator('.bubble'), 'the message is there').toBeVisible(); // in the moment of the change neither may be
    expect(await messages.locator(".bubble").boundingBox(), "it does not jump").toEqual(place);
    await expect(saying, "and nobody speaks").toHaveCount(0);
    const after = await heard() - (Date.now() - sent[0].at) / 1000 - 6;
    expect(after, "two to three seconds after the last word, as near as a full computer measures it").toBeGreaterThan(1.5);
    expect(after).toBeLessThan(3.5);
    await page.waitForTimeout(6000);
    expect(sent.map((s) => s.body), "the room says nothing").toEqual(["Ask the lead about Monday."]);
    expect(await messages.count(), "it stands there once").toBe(1);
    expect(await page.evaluate(() => (window as any).most), "one call at a time").toBe(1);
    await api.close();
  });
}

test("an answer that waits does not cut off who has begun the next sentence", async ({ page }) => {
  const api = await standIn(), all: string[] = [];
  let asked = "", answers = () => {};
  const told = new Promise<void>((done) => { answers = done; }), textOf = numbered();
  api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
  api.voice.listen = api.voice.speak = { voice: "provider:voice", place: "service", name: "Our voice", languages: ["en"], state: "ready" };
  await page.route("**/api/v1/chats/*/messages", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    all.push(route.request().postDataJSON().body);
    return route.fulfill({ status: 201, json: { id: route.request().postDataJSON().id } });
  });
  await page.route("**/api/v1/speech/listen*", async (route) => { const text = asked = textOf(route.request().postDataBuffer()!); await told; await route.fulfill({ json: { text } }).catch(() => {}); });
  await page.route("**/api/v1/speech/say", (route) => { all.push("The answer is read."); return route.fulfill({ contentType: "audio/wav", body: Buffer.from(wav(voice(1))) }); });
  await withVoice(page, { hears: false, speaks: false });
  await page.goto(api.url + "/app/#chat");
  await page.getByTestId("talk-aloud").click(); // here a pause of 1.3 seconds ends a sentence
  await page.waitForFunction(() => document.querySelector("[data-testid=talk-state]")!.textContent!.startsWith("Writing it down"));
  await expect(page.locator("[data-hears]")).toHaveCount(1);
  const comes = page.waitForResponse((r) => r.url().endsWith("/chats/lead/messages"));
  api.messages.push({ id: "a1", author: "lead", body: "The shop is ready.", created_at: new Date().toISOString() } as any); api.news();
  await comes;
  answers();
  await expect.poll(() => all.slice(0, 3)).toEqual(["Sentence 1.", "Sentence 2.", "The answer is read."]);
  expect(asked).toBe("Sentence 2.");
  await api.close();
});

type Call = { seconds: number; sound: Int16Array; before: string | null; answer: (text: string) => void; fails: () => void };
/** listenHere() with a microphone that hears what it is given, and a service that answers when it is told to. */
async function speaks(more: object = {}) {
  const w = globalThis as any, was = { fetch: w.fetch, media: Object.getOwnPropertyDescriptor(navigator, "mediaDevices"), context: w.AudioContext, node: w.AudioWorkletNode, storage: w.localStorage };
  const said: string[] = [], calls: Call[] = [], track = { on: true, stop() { track.on = false; }, label: "" };
  let ear: any;
  Object.defineProperty(navigator, "mediaDevices", { configurable: true, value: { enumerateDevices: async () => [], getUserMedia: async () => ({ getTracks: () => [track], getAudioTracks: () => [track] }) } });
  w.localStorage ??= { getItem: () => null };
  w.AudioContext = class { audioWorklet = { addModule: async () => {} }; async resume() {} createGain() { return { gain: {}, connect() {}, disconnect() {} }; } createMediaStreamSource() { return { connect() {}, disconnect() {} }; } };
  w.AudioWorkletNode = class { port: any = {}; constructor() { ear = this; } disconnect() {} };
  w.fetch = (url: string, { body, headers, signal }: any) => new Promise((done, stops) => signal.addEventListener("abort", () => stops(signal.reason)) ?? calls.push({
    seconds: Math.round((body.byteLength - 44) / 3200) / 10, sound: new Int16Array(body, 44), before: headers["x-said-before"] ?? null,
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

type Word = [at: number, word: string];
const WORD = 0.25; // seconds, see voice()
/**
 * A conversation on a clock of its own: words at their second, in a room whose noise is so many dB below them, and a
 * service that writes down after so many seconds which of them were in the sound. beside: so many dB below them
 * somebody else is heard a moment in each second, so there are short pauses and never one of two seconds.
 * others: words of somebody else, so many dB below them, that the service writes down like theirs.
 */
async function talks(words: Word[], seconds: number, { room = -60, beside = 0, takes = 0.9, shows = true, others = [] as Word[], below = -15 } = {}) {
  const x = new Float32Array(seconds * 16000), word = voice(WORD);
  let seed = 7, slow = 0;
  const loud = Math.sqrt(word.reduce((n, v) => n + v * v, 0) / word.length) * 10 ** (room / 20);
  for (let i = 0; i < x.length; i++) {
    seed = (seed * 48271) % 2147483647;
    slow = i % 1024 ? slow : 0.75 + (seed % 1000) / 2000; // from piece to piece it is louder and quieter
    x[i] = loud * slow * Math.sqrt(3) * ((seed / 2147483647) * 2 - 1);
  }
  if (beside) for (let at = 0.4; at < seconds - 1; at += 0.95) word.forEach((v, i) => { x[Math.round(at * 16000) + i] += v * 10 ** (beside / 20); });
  others.forEach(([at], n) => word.forEach((v, i) => { x[Math.round(at * 16000) + i] += v * 10 ** ((below + [0, 2, -2][n % 3]) / 20); }));
  for (const [at] of words) word.forEach((v, i) => { x[Math.round(at * 16000) + i] += v; });
  const name = (s: Int16Array) => s.slice(0, 12).join(), places = new Map<string, number>(), all = new Int16Array(wav(x), 44);
  for (let i = 0; i + 1024 <= all.length; i += 1024) places.set(name(all.subarray(i)), i / 16000);
  let now = 0, most = 0;
  const was = performance.now, said: { text: string; at: number }[] = [], shown: { text: string; at: number }[] = [];
  performance.now = () => now * 1000;
  const one = await speaks({ shows, onWords: (text: string) => shown.push({ text, at: now }), onSaid: (text: string) => said.push({ text, at: now }) });
  const at: number[] = [], over = new Set<number>();
  try {
    for (let i = 0; i + 1024 <= x.length; i += 1024) {
      now = (i + 1024) / 16000;
      await one.hears(x.slice(i, i + 1024));
      while (at.length < one.calls.length) { if (at.length) over.add(at.length - 1); at.push(now); } // it asks again only when the last one is over
      const last = at.length - 1;
      if (last < 0 || over.has(last) || now < at[last] + takes) continue;
      // Where this sound begins in all that there was. A part of it can be silenced.
      const { sound } = one.calls[last], first = Math.max(0, sound.findIndex((v) => v !== 0) >> 10), from = (places.get(name(sound.subarray(first * 1024))) ?? now) - first * 0.064, to = from + sound.length / 16000;
      const heard = ([t]: Word) => t >= from - 0.1 && t + WORD <= to + 0.05 && [0.06, 0.12, 0.18].every((d) => sound.subarray(Math.round((t + d - from) * 16000)).slice(0, 160).some((v) => v !== 0));
      over.add(last);
      const mine = words.filter(heard), theirs = others.filter((o) => heard(o) && !words.some(([t]) => Math.abs(t - o[0]) < WORD)); // the louder one counts
      await one.answers([...mine, ...theirs].sort((a, b) => a[0] - b[0]).map(([, w]) => w).join(" "));
    }
  } finally { performance.now = was; one.ends(); }
  most = one.calls.length;
  return { said, shown, calls: most, heard: one.calls.reduce((n, c) => n + c.seconds, 0) };
}
const spoken = (text: string, at = 1.5, every = 0.45): Word[] => text.split(" ").map((w, i) => [at + i * every, w]);
const ending = (words: Word[]) => words.at(-1)![0] + WORD;

test.describe("without a browser", () => {
  test.describe.configure({ mode: "serial" });

  for (const [where, noise] of [["quiet", {}], ["with a fan", { room: -14 }], ["with people farther away", { beside: -10 }], ["with people beside them", { beside: -6 }]] as const) for (const takes of [0.6, 1.5]) {
    const how = { ...noise, takes };

    test(`the words are there while somebody speaks, and end the thought: a room ${where}, a service that needs ${takes} s`, async () => {
      const words = spoken("Please ask the lead of the shop whether it is ready"), one = await talks(words, 16, how);
      expect(one.shown[0].at, "soon after the first words").toBeLessThan(words[0][0] + 1.6 + takes);
      const early = one.shown.filter((s) => s.at < ending(words));
      expect(early.length, "more and more of them").toBeGreaterThan(1);
      expect(one.said.map((s) => s.text)).toEqual(["Please ask the lead of the shop whether it is ready"]);
      const after = one.said[0].at - ending(words);
      expect(after, "about two seconds after the last one").toBeGreaterThan(1.8);
      expect(after, "and it takes a call or two to know it where others are heard").toBeLessThan("beside" in noise ? 3 + 2 * takes : 2.6 + takes);
    });

    test(`who thinks for a second and a half goes on with the same message: a room ${where}, a service that needs ${takes} s`, async () => {
      const first = spoken("Please ask the lead"), words = [...first, ...spoken("whether the shop is ready", ending(first) + 1.5)];
      const one = await talks(words, 16, how);
      expect(one.said.map((s) => s.text)).toEqual(["Please ask the lead whether the shop is ready"]);
    });

    test(`no word is lost or comes twice, however long the pause is: a room ${where}, a service that needs ${takes} s`, async () => {
      for (let pause = 1; pause <= 4.5; pause += 0.25) {
        const first = spoken("Please ask the lead"), words = [...first, ...spoken("whether the shop is ready", ending(first) + pause)];
        const one = await talks(words, 18, how);
        expect(one.said.map((s) => s.text).join(" "), `a pause of ${pause} s`).toBe("Please ask the lead whether the shop is ready");
      }
    });
  }

  // The user's room: a television, or people who talk. Their words are understood too, and there is always a next one.
  for (const takes of [0.4, 0.9, 1.5]) test(`a second voice 15 dB below the person goes on without an end: their message goes out, without its words, with a service that needs ${takes} s`, async () => {
    for (let begins = 3; begins < 3.6; begins += 0.1) {
      const first = spoken("Please ask the lead", begins), words = [...first, ...spoken("whether the shop is ready", ending(first) + 1.5)];
      const next = spoken("and then tell me about it", ending(words) + (begins > 3.45 ? 40 : 7)), end = ending(next) + 9;
      const others = spoken(Array.from({ length: Math.floor((end - 1) / 0.45) }, (_, i) => `x${i}`).join(" "), 0.3);
      const one = await talks([...words, ...next], end, { takes, others }), mine = (text: string) => text.split(" ").filter((w) => !/^x\d/.test(w)).join(" ");
      // One that touches a word of theirs nobody can take out of the sound.
      const away = others.filter(([t]) => [...words, ...next].every(([w]) => t > w + WORD + 0.1 || t + WORD < w - 0.1)).map(([, w]) => w);
      const alien = (text: string) => text.split(" ").filter((w) => away.includes(w));
      expect(one.said.map((s) => mine(s.text)), `the second voice alone is no message, begun at ${begins.toFixed(1)}`).toEqual(["Please ask the lead whether the shop is ready", "and then tell me about it"]);
      expect(one.said.flatMap((s) => alien(s.text)), "its words are not sent").toEqual([]);
      expect(one.shown.filter((s) => s.at > ending(words)).flatMap((s) => alien(s.text)), "nor shown, once the person was heard").toEqual([]);
      for (const [i, last] of [words, next].entries()) expect(one.said[i].at - ending(last), "within about three seconds").toBeLessThan(2.4 + takes);
    }
  });

  // Whether somebody else is heard can turn out in the middle of a sentence, also while a call is on its way.
  for (const takes of [0.9, 1.5, 2]) test(`no word is lost where somebody makes a noise each second, whenever the person begins, with a service that needs ${takes} s`, async () => {
    for (const beside of [-10, -14]) for (const pause of [1, 1.5]) for (let begins = 3.5; begins < 3.98; begins += 0.05) {
      const first = spoken("Please ask the lead", begins), words = [...first, ...spoken("whether the shop is ready", ending(first) + pause)];
      const one = await talks(words, ending(words) + 9, { takes, beside });
      expect(one.said.map((s) => s.text).join(" "), `${beside} dB, a pause of ${pause} s, begun at ${begins.toFixed(2)}`).toBe("Please ask the lead whether the shop is ready");
    }
  });

  test("who alone goes on more quietly loses no word", async () => {
    const one = await speaks({ shows: true, onWords() {} }), quiet = voice(1, 0.3 / 5), sound = () => one.calls.at(-1)!.sound;
    await one.hears(silence(1), voice(2), quiet, quiet, quiet);
    for (let i = 0; i < 4; i++) { await one.answers(`Ask the lead ${"please ".repeat(i)}`); await one.hears(quiet); }
    const tail = sound().slice(-8000);
    expect(tail.some((v) => Math.abs(v) > 300), "the service gets what they said more quietly").toBe(true);
    one.ends();
  });

  test("who speaks for long without a pause reads all of it, and nothing is heard again and again", async () => {
    const text = Array.from({ length: 90 }, (_, i) => `w${i}`).join(" "), words = spoken(text);
    for (const beside of [0, -10]) {
      const one = await talks(words, 48, { beside });
      expect(one.said.map((s) => s.text)).toEqual([text]);
      expect(one.heard / 41, "so many times each second goes to the service").toBeLessThan(9);
      let before = "";
      for (const { text } of one.shown) { expect(text.startsWith(before), "no word goes away").toBe(true); before = text; }
    }
  });

  test("the end of a sentence does not wait longer because of the calls before it", async () => {
    for (const takes of [0.6, 0.9, 1.5]) for (let more = 0; more < 6; more++) {
      const words = spoken("Please ask the lead of the shop whether it is ready".split(" ").slice(0, 5 + more).join(" "));
      const [as, now] = [await talks(words, 12, { takes, shows: false }), await talks(words, 12, { takes })];
      expect(now.said.map((s) => s.text)).toEqual(as.said.map((s) => s.text));
      expect(now.said[0].at, `${words.length} words, ${takes} s`).toBeLessThanOrEqual(as.said[0].at + 0.07);
    }
  });

  test("other marks and capitals are no new words, and one that is missing for once does not go away", async () => {
    const shown: string[] = [], one = await speaks({ shows: true, onWords: (w: string) => shown.push(w) });
    await one.hears(silence(1), voice(1));
    for (const text of ["Ask the", "ask the lead", "Ask the lead.", "Ask the", "Ask the lead, please"]) { await one.answers(text); await one.hears(voice(1)); }
    expect(shown).toEqual(["Ask the", "ask the lead", "Ask the lead, please"]);
    one.ends();
  });

  test("what the person has read is what goes out", async () => {
    const one = await speaks({ shows: true, onWords() {} });
    await one.hears(silence(1), voice(1));
    await one.answers("Ask the lead");
    for (let i = 0; i < 6 && !one.said.length; i++) { await one.hears(voice(1)); await one.answers("Ask the"); }
    expect(one.said, "the last word was missing for once").toEqual(["Ask the lead"]);
    one.ends();
  });

  test("while somebody speaks there is one call at a time, and one that fails is not repeated at once", async () => {
    const one = await speaks({ shows: true, onWords() {} });
    await one.hears(silence(1), voice(5));
    expect(one.calls.length, "one that takes long").toBe(1);
    await one.answers("Ask");
    await one.hears(voice(0.1));
    expect(one.calls.length).toBe(2);
    await one.fails();
    await one.hears(voice(1));
    expect(one.calls.length).toBe(2);
    await one.hears(voice(1));
    expect(one.calls.length).toBe(3);
    await one.fails();
    await one.hears(silence(2.5));
    await one.answers("Ask the lead.");
    expect(one.said, "a call that failed on the way costs nothing").toEqual(["Ask the lead."]);
    one.ends();
  });

  test("with hold to record the words end nothing", async () => {
    const shown: string[] = [], one = await speaks({ shows: true, whole: true, onWords: (w: string) => shown.push(w) });
    await one.hears(silence(1), voice(2));
    for (let i = 0; i < 8; i++) { await one.answers("Ask the lead."); await one.hears(silence(1), voice(0.3)); }
    expect([shown, one.said]).toEqual([["Ask the lead."], []]);
    one.ends();
  });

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
      const heard: unknown[] = [], one = await speaks({ onSaid: (...all: unknown[]) => heard.push(all.slice(0, 3)) });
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
