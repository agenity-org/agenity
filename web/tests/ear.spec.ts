// The ear in the page itself ("This device", docs/adr/0025): the choice, what it fetches, and a
// conversation with it. The model has 33 MB, so most tests have a stand-in for the worker. The
// last one has the real program and the real model, which Agenity fetches from its makers. It runs
// only when it is asked for: AGENITY_TEST_EAR=1 npm run test:page -- ear.spec.ts
import { createHash } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { gzipSync } from "node:zlib";
import { test, expect, type Page } from "@playwright/test";
import { agent, standIn, type StandIn } from "./stand-in";
import { paleTexts } from "./contrast";
import { silence, withVoice } from "./browser-voice";
import { wav } from "../src/lib/speech.js";
import { openSettings } from "./page";
import { endAll, notBuilt, program } from "./program";

// "Think of the skiing route as of a similar hiking route." From FLEURS (Google, CC BY 4.0),
// English, test set, 16 bit.
const said = readFileSync(fileURLToPath(new URL("./says-a-sentence.wav", import.meta.url)));
const sentence = Float32Array.from({ length: (said.length - 44) / 2 }, (_, i) => said.readInt16LE(44 + 2 * i) / 32768);
const FILE = join(tmpdir(), `agenity-says-a-sentence-${process.pid}.wav`);
writeFileSync(FILE, Buffer.from(wav(Float32Array.from([...silence(1), ...sentence, ...silence(60)]))));
test.use({ locale: "en-GB", launchOptions: { args: ["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", `--use-file-for-fake-audio-capture=${FILE}`] } });

const DEVICE = { voice: "device", place: "device" }, BROWSER = { voice: "browser", place: "browser" };
const LISTENS = "Listening. A short pause sends what you said.";
let api: StandIn;
let pageErrors: string[];
let sent: string[], asked: string[], others: string[];
let files: { sha256: string; bytes: number; languages?: string[] }[];
let answer: (sum: string) => { status?: number; body?: Buffer; json?: object };

test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
  sent = []; asked = []; others = []; pageErrors = [];
  files = api.voice.voices.find((v: any) => v.id === "device").at[0].files;
  answer = () => ({ body: gzipSync("no model") });
  page.on("pageerror", (e) => pageErrors.push(e.message));
  page.on("request", (r) => { if (!/^(http:\/\/127\.0\.0\.1:|data:|blob:)/.test(r.url())) others.push(r.url()); });
  await page.route("**/api/v1/speech/files/*", (route) => { const sum = route.request().url().split("/").at(-1)!; asked.push(sum); return route.fulfill(answer(sum)); });
  await page.route("**/api/v1/speech/listen*", (route) => { others.push("the sound"); return route.fulfill({ json: { text: "" } }); });
  await page.route("**/api/v1/chats/lead/messages", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    sent.push(route.request().postDataJSON().body);
    return route.fulfill({ status: 201, json: {} });
  });
});
test.afterEach(async () => {
  await api.close();
  await endAll();
  expect(pageErrors, "errors on the page").toEqual([]);
  expect(others, "nothing goes to anybody else, and no sound goes anywhere").toEqual([]);
});

/** A worker that understands what `says` has for the number of pieces that it has got, and at the end `all`. */
const worker = (page: Page, all: string, { fails = false } = {}) => page.addInitScript(([all, fails]) => {
  const w = window as any;
  w.workers = [];
  w.Worker = class {
    onmessage: any; over = false; pieces = 0; languages: string[] = [];
    constructor() { w.workers.push(this); }
    says(data: object) { setTimeout(() => { if (!this.over) this.onmessage({ data }); }); }
    postMessage(m: any) {
      if ("model" in m) this.says(fails ? { failed: "out of memory" } : { ready: true });
      if ("begin" in m) { this.pieces = 0; this.languages.push(m.language); }
      if ("sound" in m && ++this.pieces % 10 === 0) this.says({ words: m.sound, text: (all as string).split(" ").slice(0, this.pieces / 10).join(" ") });
      if ("end" in m) this.says({ said: m.end, text: all });
    }
    terminate() { this.over = true; }
  };
}, [all, fails]);
const works = (page: Page) => page.evaluate(() => (window as any).workers.filter((w: any) => !w.over).length);
/** The files that were asked for since the last look: "voices" for the one that every language needs, else the first language. */
const fetched = () => asked.splice(0).map((sum) => files.find((f) => f.sha256 === sum)?.languages?.[0] ?? "voices").sort();

const box = (page: Page) => page.getByTestId("setup-voice");
const card = (page: Page, name: string) => box(page).locator(".card").filter({ has: page.locator("b", { hasText: new RegExp(`^${name}$`) }) });
const press = (page: Page, name: string) => box(page).getByRole("button", { name, exact: true });
/** "Try it" says something first, and then it listens. */
async function tries(page: Page) {
  await press(page, "Try it").click();
  await expect(page.getByTestId("voice-try")).toContainText("You hear: ");
  await expect.poll(async () => {
    await page.evaluate(() => { const s = window.speechSynthesis as any; if (s.now) s.ends(); }); // each sentence
    return page.getByTestId("voice-try").textContent();
  }).not.toContain("You hear: ");
}
const line = (page: Page) => page.getByTestId("talk-aloud-state");
async function opens(page: Page, can = {}) {
  await withVoice(page, can);
  await page.goto(api.url + "/app/");
}
/** The device was chosen before. */
function chosen() {
  const v = api.voice.voices.find((v: any) => v.id === "device");
  api.voice.chosen = true;
  api.voice.listen = { ...DEVICE, name: v.name, languages: v.listens.languages, state: "ready", files };
}
async function talks(page: Page) {
  await page.getByRole("tab", { name: "Chat" }).first().click();
  await page.getByTestId("talk-aloud").click();
}

for (const width of [1280, 390]) {
  test(`one click fetches it once, and who reads out stays (${width} wide)`, async ({ page }, info) => {
    await page.setViewportSize({ width, height: 900 });
    api.voice.voices.unshift({ id: "provider:voice", name: "Our voice", about: "The speech service that this installation brings.", speaks: {}, at: [{ place: "service" }] });
    api.voice.speak = { voice: "provider:voice", place: "service", name: "Our voice", languages: ["en"], voices: ["anna"], state: "ready" };
    await page.route("**/api/v1/speech/say", (route) => route.fulfill({ status: 502, json: { error: "Our voice does not answer." } })); // so the browser reads
    await worker(page, "Good morning.");
    await opens(page);
    await openSettings(page, "Voice");
    await expect(card(page, "This device")).toContainText("Private, and works without a graphics card. It fetches about 35 MB once for each language.");
    await card(page, "This device").locator("b").click();
    expect([asked, api.voices], "nothing comes without a word of the person").toEqual([[], []]);
    await page.screenshot({ path: info.outputPath("ear.png") });
    expect(await paleTexts(page, '[data-testid="setup-voice"]')).toEqual([]);
    await press(page, "Switch it on").click();
    await expect(page.getByTestId("voice-state")).toContainText("It is ready.");
    expect(api.voices).toEqual([{ listen: DEVICE, speak: { voice: "provider:voice", place: "service" } }]);
    expect(fetched()).toEqual(["en", "voices"]);

    await page.reload();
    await openSettings(page, "Voice");
    await expect(card(page, "This device").getByRole("radio"), "it is kept").toBeChecked();
    await page.getByLabel("Spoken language", { exact: true }).selectOption("tr-TR");
    await tries(page);
    await expect(page.getByTestId("voice-try")).toContainText("This device fetches what it needs for this language, about 31 MB. That is only once.");
    await expect(page.getByTestId("voice-try")).toContainText("You said: “Good morning.”", { timeout: 15_000 });
    expect(await page.evaluate(() => (window as any).workers.at(-1).languages)).toEqual(["tr"]);
    expect(fetched(), "only what is not there yet").toEqual(["tr"]);
    await tries(page);
    await expect(page.getByTestId("voice-try")).toContainText("You said: “Good morning.”", { timeout: 15_000 });
    expect(fetched()).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), "nothing sticks out").toBeLessThanOrEqual(0);

    await card(page, "Your browser's voice").locator("b").click();
    await expect.poll(() => api.voices.at(-1)).toEqual({ listen: BROWSER, speak: BROWSER });
  });
}

test("when it cannot be fetched one sentence says so, and all stays as it was", async ({ page }) => {
  const why = "What it needs to listen cannot be fetched: this Agenity does not reach models.example.";
  answer = () => ({ status: 502, json: { error: why } });
  await opens(page);
  await openSettings(page, "Voice");
  await card(page, "This device").locator("b").click();
  await press(page, "Switch it on").click();
  await expect(card(page, "This device").getByRole("alert")).toHaveText(why);
  await expect(card(page, "Your browser's voice")).toContainText("In use");
  expect(api.voices).toEqual([]);
  await page.keyboard.press("Escape");
  await talks(page);
  await expect(line(page)).toContainText("Your browser turns your speech into text.");
});

test("the program starts in this browser, and a model that is none is not taken", async ({ page }) => {
  await opens(page);
  await openSettings(page, "Voice");
  await card(page, "This device").locator("b").click();
  const comes = api.holdFile("tinyasr");
  await press(page, "Switch it on").click();
  await expect.poll(() => asked.length).toBe(2);
  await page.waitForTimeout(500);
  await expect(card(page, "This device").getByRole("alert"), "it waits for its program").toHaveCount(0);
  comes();
  await expect(card(page, "This device").getByRole("alert")).toHaveText("This browser cannot do that by itself. A newer one can.");
  expect(api.voices).toEqual([]);
});

test("the words stand there while somebody speaks, and a pause sends them", async ({ page }) => {
  chosen();
  await worker(page, "Make a page for my shop.");
  await opens(page, { hears: false }); // Firefox, for example
  await talks(page);
  await expect(line(page)).toContainText("This device turns your speech into text.");
  await expect(line(page)).toContainText("about 35 MB. That is only once.");
  await expect(line(page)).toContainText("You are speaking.");
  await expect(line(page).locator("q")).toHaveText("Make a page");
  expect(sent, "nobody has paused yet").toEqual([]);
  await expect.poll(() => sent, { timeout: 15_000 }).toEqual(["Make a page for my shop."]);
  await expect(line(page).getByRole("status")).toHaveText(LISTENS);
  expect(await works(page)).toBe(1);
  await page.getByRole("button", { name: "Stop", exact: true }).click();
  await expect(line(page)).toHaveCount(0);
  await talks(page);
  await expect(line(page).getByRole("status")).toHaveText(LISTENS);
  expect(await works(page), "the model is still in the memory").toBe(1);
});

test("another microphone in the middle of it, and only one listens", async ({ page }) => {
  chosen();
  await worker(page, "Make a page for my shop.");
  await page.addInitScript(() => {
    const w = window as any, d = navigator.mediaDevices, get = d.getUserMedia.bind(d);
    w.tracks = [];
    d.getUserMedia = async (c) => { const s = await get(c); w.tracks.push(...s.getAudioTracks()); return s; };
  });
  const from = () => page.evaluate(() => (window as any).tracks.filter((t: any) => t.readyState === "live").map((t: any) => t.label));
  await opens(page, { hears: false });
  await talks(page);
  await expect(line(page).getByRole("status")).toHaveText(/Listening|You are speaking/);
  await line(page).getByRole("button", { name: "Voice settings" }).click();
  await page.getByTestId("voice-rows").getByLabel("Microphone", { exact: true }).selectOption("Fake Audio Input 2");
  await page.keyboard.press("Escape"); // the settings listen too, for the bar that shows how loud it is
  await expect(page.getByTestId("voice-rows")).toHaveCount(0);
  await expect.poll(from).toEqual(["Fake Audio Input 2"]);
  await expect.poll(() => sent, { timeout: 15_000 }).toEqual(["Make a page for my shop."]);
  expect(await works(page)).toBe(1);
  await line(page).getByRole("button", { name: "Stop", exact: true }).click();
  await expect.poll(from, "the microphone is free again").toEqual([]);
});

test("while it cannot listen the browser does it, and the page says so", async ({ page }) => {
  chosen();
  await worker(page, "", { fails: true });
  await opens(page);
  await talks(page);
  await expect(line(page)).toContainText("This device cannot do it at the moment, so your browser listens now. Please say that again. " + LISTENS);
  await expect(line(page)).toContainText("Your browser turns your speech into text.");
  await page.evaluate(() => (window as any).ears.at(-1).hears("Make a page"));
  await expect.poll(() => sent).toEqual(["Make a page"]);
});

test("it stops in the middle of a sentence: the browser goes on", async ({ page }) => {
  chosen();
  await worker(page, "Make a page for my shop.");
  await opens(page);
  await talks(page);
  await expect(line(page).locator("q")).toHaveText("Make a page");
  await page.evaluate(() => (window as any).workers.at(-1).says({ failed: "out of memory" }));
  await expect(line(page)).toContainText("This device cannot do it at the moment, so your browser listens now.", { timeout: 15_000 });
  expect(sent).toEqual([]);
});

for (const [why, words] of [["NotAllowedError", "The browser may not use the microphone."], ["NotFoundError", "There is no microphone."]]) {
  test(`it says why there is no sound: ${why}`, async ({ page }) => {
    chosen();
    await worker(page, "");
    await page.addInitScript((why) => { navigator.mediaDevices.getUserMedia = () => Promise.reject(new DOMException("no", why)); }, why);
    await opens(page);
    await talks(page);
    await expect(line(page)).toContainText(words);
  });
}

test("the program is the one of its makers, and it can reach nothing but a clock", async () => {
  const ear = (name: string) => readFileSync(fileURLToPath(new URL("../src/lib/ear/" + name, import.meta.url)));
  for (const name of ["tinyasr.wasm", "tinyasr-relaxed.wasm"]) {
    const bytes = ear(name);
    expect(ear("NOTICE").toString()).toContain(`sha256 ${createHash("sha256").update(bytes).digest("hex")} ${name}\n`);
    expect(WebAssembly.Module.imports(await WebAssembly.compile(bytes))).toEqual([{ module: "env", name: "now", kind: "function" }]);
  }
});

test("the real one understands a sentence, in the real program", async ({ page }) => {
  test.skip(!process.env.AGENITY_TEST_EAR || notBuilt, "it fetches 35 MB from the makers of the model");
  test.setTimeout(180_000);
  const a = await program("none");
  await withVoice(page, { hears: false });
  await page.goto(`http://127.0.0.1:${a.port}/app/`);
  await openSettings(page, "Voice");
  await card(page, "This device").locator("b").click();
  await page.unroute("**/api/v1/speech/files/*");
  await press(page, "Switch it on").click();
  await expect(page.getByTestId("voice-state")).toContainText("It is ready.", { timeout: 120_000 });
  await tries(page);
  await expect(page.getByTestId("voice-try"), "the words come while it is said").toContainText("You are saying: “Think of", { timeout: 15_000 });
  await expect(page.getByTestId("voice-try")).toContainText("You said: “Think of the skiing route as of a similar hiking route.”", { timeout: 15_000 });
});
